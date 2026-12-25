package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"
)

// speedHost is the service behind the networkQuality tool on Macs. Cloudflare's
// allows only a few tests an hour.
const speedHost = "https://mensura.cdn-apple.com/api/v1/gm"

var errBusy = errors.New("the speed test service is turning tests away")

// network is what the operating system knows about the current connection.
type network struct {
	device string // en0, or Wi-Fi on Windows
	router string // empty when there is none, as with some VPNs
	// pings are the router's answer times. pinged says how many were sent.
	pings  []time.Duration
	pinged int
	// signal is the Wi-Fi strength in dBm, or 0 when not on Wi-Fi.
	signal int
	// link describes the Wi-Fi connection, such as the channel.
	link string
}

// reach is how far out from this computer things work.
type reach struct {
	internet time.Duration // answer time, 0 when unreachable
	names    bool          // website names can be looked up
	web      bool          // a known page loads without being replaced by a login page
}

func init() {
	var quick bool
	netCmd := &cobra.Command{
		Use:   "net",
		Short: "Check Wi-Fi and internet, and find where a problem is",
		Long: "Check the Wi-Fi signal, router, internet and speed, then say whether a problem is\n" +
			"the computer, the router or the internet provider.\n\n" +
			"The speed test uses Apple's servers. It takes about 10 seconds and can use a few hundred\n" +
			"megabytes on a fast connection. Skip it with --quick.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
				return fmt.Errorf("net does not work on %s yet", runtime.GOOS)
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), checkupTimeout)
			defer cancel()
			out := cmd.OutOrStdout()
			fmt.Fprint(out, "Checking the connection...\n\n")
			checkNet(ctx, !quick, func(f []finding) { printFindings(out, f) })
			return nil
		},
	}
	netCmd.Flags().BoolVarP(&quick, "quick", "q", false, "skip the speed test")
	rootCmd.AddCommand(netCmd)
}

// checkNet runs the network checks, ending with where the problem is, if any.
func checkNet(ctx context.Context, speed bool, show func([]finding)) []finding {
	n, err := currentNetwork(ctx)
	if err != nil {
		n = network{}
	}
	r := measureReach(ctx)
	all := netFindings(n, r)
	show(all)
	if speed && r.internet > 0 && r.web {
		found := speedFindings(ctx, speedHost)
		show(found)
		all = append(all, found...)
	}
	verdict := []finding{diagnose(n, r)}
	show(verdict)
	return append(all, verdict...)
}

func netFindings(n network, r reach) []finding {
	var all []finding
	if n.signal != 0 {
		f := finding{Name: "Wi-Fi signal", Value: "Strong"}
		switch {
		case n.signal < -75:
			f.Value, f.Status, f.Advice = "Very weak", bad, "Move closer to the router, or add an access point here."
		case n.signal < -67:
			f.Value, f.Status, f.Advice = "Weak", warn, "Calls and video may stutter here. Closer to the router is better."
		case n.signal < -55:
			f.Value = "Fine"
		}
		f.Value += fmt.Sprintf(" (%d dBm)", n.signal)
		if n.link != "" {
			f.Value += ", " + n.link
		}
		all = append(all, f)
	}
	if n.router != "" {
		f := finding{Name: "Router"}
		switch lost := n.pinged - len(n.pings); {
		case len(n.pings) == 0 && r.internet > 0:
			f.Value, f.Status = "Works, but doesn't answer timing tests", info
		case len(n.pings) == 0:
			f.Value, f.Status = "Not answering", bad
		case lost > 0:
			f.Value = fmt.Sprintf("Missed %d of %d tests", lost, n.pinged)
			f.Status, f.Advice = warn, "The link to the router is dropping. Try a cable or move closer."
		default:
			f.Value = "Answers in " + milliseconds(average(n.pings))
			if average(n.pings) > 50*time.Millisecond {
				f.Status, f.Advice = warn, "That is slow for something in the same building. Move closer, or see what else is using the Wi-Fi."
			}
		}
		all = append(all, f)
	}
	internet := finding{Name: "Internet", Value: "Not reachable", Status: bad}
	if r.internet > 0 {
		internet.Value, internet.Status = "Answers in "+milliseconds(r.internet), good
		if r.internet > 150*time.Millisecond {
			internet.Status, internet.Advice = warn, "Slow to respond, so pages and calls will feel laggy."
		}
	}
	all = append(all, internet)
	if r.internet > 0 {
		names := finding{Name: "Website names", Value: "Looked up fine"}
		if !r.names {
			names.Value, names.Status = "Can't be looked up", bad
		}
		all = append(all, names)
	}
	if n.device != "" {
		address := localAddress()
		if address != "" {
			all = append(all, finding{Name: "Local address", Value: address + " on " + n.device, Status: info, Private: true})
		}
	}
	return all
}

// diagnose says which link in the chain is broken: computer, router or provider.
func diagnose(n network, r reach) finding {
	f := finding{Name: "Verdict", Status: bad}
	switch {
	case r.internet > 0 && r.names && r.web:
		f.Status, f.Value = good, "The connection works"
	case r.internet > 0 && !r.names:
		f.Value = "The problem is DNS, which turns website names into addresses"
		f.Advice = "Restart the router if clearing the DNS cache doesn't help."
		f.Run = "sef repair dns"
	case r.internet > 0:
		f.Status, f.Value = warn, "Something is blocking web pages"
		f.Advice = "Public Wi-Fi often needs you to sign in first. Open a browser and look for a login page."
	case n.device == "":
		f.Value = "The problem is on this computer: it isn't connected to a network"
		f.Advice = "Turn Wi-Fi on and join a network, or plug in a cable."
	case n.router == "":
		f.Value = "Connected, but there is no router to test"
		f.Advice = "If a VPN is on, turn it off and run this again."
	case len(n.pings) > 0:
		f.Value = "The problem is past the router, most likely the internet provider"
		f.Advice = "Restart the modem and router. If it stays down, call the provider."
	default:
		f.Value = "The problem is between this computer and the router"
		f.Advice = "Restart the router. If other devices work, turn this computer's Wi-Fi off and on."
	}
	return f
}

func measureReach(ctx context.Context) reach {
	var r reach
	// Plain addresses, so this works even when name lookups are broken.
	for _, address := range []string{"1.1.1.1:443", "8.8.8.8:443"} {
		var times []time.Duration
		for range 3 {
			start := time.Now()
			conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", address)
			if err != nil {
				break
			}
			times = append(times, time.Since(start))
			conn.Close()
		}
		if len(times) > 0 {
			r.internet = average(times)
			break
		}
	}
	if r.internet == 0 {
		return r
	}
	// Apple's page for spotting login pages always says Success.
	client := &http.Client{Timeout: 10 * time.Second}
	page, err := get(client, "http://captive.apple.com/hotspot-detect.html", "")
	var lookup *net.DNSError
	r.names = !errors.As(err, &lookup)
	r.web = err == nil && strings.Contains(string(page), "Success")
	return r
}

func speedFindings(ctx context.Context, host string) []finding {
	down, downErr := measureSpeed(ctx, func(ctx context.Context, count *atomic.Int64) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/large", nil)
		if err != nil {
			return err
		}
		return transfer(req, count)
	})
	up, upErr := measureSpeed(ctx, func(ctx context.Context, count *atomic.Int64) error {
		body := &counter{io.LimitReader(zeros{}, 10_000_000), count}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/slurp", body)
		if err != nil {
			return err
		}
		req.ContentLength = 10_000_000
		return transfer(req, nil)
	})
	if err := errors.Join(downErr, upErr); err != nil {
		f := finding{Name: "Speed", Value: "Couldn't measure it", Status: unknown}
		if errors.Is(err, errBusy) {
			f.Value += ": too many speed tests from this connection lately"
		}
		return []finding{f}
	}
	f := finding{Name: "Speed", Value: fmt.Sprintf("%.0f Mbps down, %.0f Mbps up", down, up)}
	if down < 25 || up < 3 {
		f.Status = warn
		f.Advice = "Slow for video calls and streaming. Test again next to the router: if it's still slow, ask the provider."
	}
	return []finding{f}
}

// measureSpeed runs four transfers at once and returns megabits per second. The
// first second is ignored because connections start slow. A server that turns
// some transfers away would make the number wrong, so any error is returned.
func measureSpeed(ctx context.Context, send func(context.Context, *atomic.Int64) error) (float64, error) {
	const warmup, length = time.Second, 4 * time.Second
	ctx, cancel := context.WithTimeout(ctx, warmup+length)
	defer cancel()
	var count atomic.Int64
	failed := make(chan error, 4)
	for range 4 {
		go func() {
			for ctx.Err() == nil {
				if err := send(ctx, &count); err != nil {
					if ctx.Err() == nil {
						failed <- err
					}
					return
				}
			}
		}()
	}
	time.Sleep(warmup)
	before, start := count.Load(), time.Now()
	select {
	case err := <-failed:
		return 0, err
	case <-ctx.Done():
	}
	received := count.Load() - before
	if received == 0 {
		return 0, errors.New("nothing was transferred")
	}
	return float64(received) * 8 / 1e6 / time.Since(start).Seconds(), nil
}

func transfer(req *http.Request, count *atomic.Int64) error {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return errBusy
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	body := io.Reader(resp.Body)
	if count != nil {
		body = &counter{body, count}
	}
	_, err = io.Copy(io.Discard, body)
	return err
}

// counter adds up the bytes read through it.
type counter struct {
	io.Reader
	count *atomic.Int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.count.Add(int64(n))
	return n, err
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// localAddress is this computer's address on its own network. Nothing is sent.
func localAddress() string {
	conn, err := net.Dial("udp", "1.1.1.1:443")
	if err != nil {
		return ""
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func average(times []time.Duration) time.Duration {
	var total time.Duration
	for _, t := range times {
		total += t
	}
	return total / time.Duration(len(times))
}

func milliseconds(d time.Duration) string {
	if d < time.Millisecond {
		return "under 1 ms"
	}
	return fmt.Sprintf("%d ms", d.Milliseconds())
}
