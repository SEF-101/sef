package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SEF-101/sef/internal/config"
	"github.com/spf13/cobra"
)

// wakeWait is how long to look for signs of life. A computer that was off can take a minute.
const wakeWait = 90 * time.Second

func init() {
	var save, forget string
	var this, noWait bool
	cmd := &cobra.Command{
		Use:   "wake [name]",
		Short: "Turn on another computer on this network",
		Long: "Turn on a sleeping computer on the same network, or one that's off if it allows that.\n\n" +
			"First run sef wake --this on the computer you want to wake. It says whether that's allowed,\n" +
			"and shows what to type on this one to save it. A cable works best: many computers can't be\n" +
			"woken over Wi-Fi.",
		Example: "  sef wake --this\n  sef wake --save office 3c:22:fb:01:02:03 192.168.1.20\n  sef wake office",
		Args:    cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			out := cmd.OutOrStdout()
			switch {
			case this:
				return showThis(ctx, out)
			case save != "":
				if len(args) == 0 {
					return fmt.Errorf("add its address, as in: sef wake --save %s 192.168.1.20", quoted(save))
				}
				return saveWake(ctx, out, save, args)
			case len(args) > 1:
				return errors.New("one computer at a time")
			}
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if forget != "" {
				name, _, err := findComputer(cfg.Computers, forget)
				if err != nil {
					return err
				}
				if err := config.ForgetComputer(name); err != nil {
					return err
				}
				fmt.Fprintf(out, "Forgot %s.\n", name)
				return nil
			}
			if len(args) == 0 {
				listComputers(out, cfg.Computers)
				return nil
			}
			name := args[0]
			var c config.Computer
			if hardware, err := parseHardware(name); err == nil {
				c.Hardware = hardware.String()
			} else if name, c, err = findComputer(cfg.Computers, name); err != nil {
				return err
			}
			return wake(ctx, out, name, c, noWait)
		},
	}
	cmd.Flags().StringVarP(&save, "save", "s", "", "save a computer under this name, by its address")
	cmd.Flags().StringVar(&forget, "forget", "", "forget a saved computer")
	cmd.Flags().BoolVar(&this, "this", false, "show this computer's address and whether it can be woken")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "don't wait to see if it answers")
	cmd.MarkFlagsMutuallyExclusive("save", "forget", "this")
	rootCmd.AddCommand(cmd)
}

func listComputers(out io.Writer, computers map[string]config.Computer) {
	if len(computers) == 0 {
		fmt.Fprintln(out, "No computers are saved yet. On the one you want to wake, run this:\n\n  sef wake --this\n\n"+
			"It shows what to type here to save it.")
		return
	}
	for _, name := range slices.Sorted(maps.Keys(computers)) {
		fmt.Fprintf(out, "  %-14s %-15s %s\n", name, computers[name].Address, computers[name].Hardware)
	}
	fmt.Fprintf(out, "\nTo turn one on: sef wake %s\n", quoted(slices.Min(slices.Collect(maps.Keys(computers)))))
}

func findComputer(computers map[string]config.Computer, name string) (string, config.Computer, error) {
	for saved, c := range computers {
		if strings.EqualFold(saved, name) {
			return saved, c, nil
		}
	}
	return "", config.Computer{}, fmt.Errorf("no computer is saved as %q. See the list with: sef wake", name)
}

// saveWake remembers a computer by its hardware address, its network address, or both.
func saveWake(ctx context.Context, out io.Writer, name string, addresses []string) error {
	name = strings.TrimSpace(name)
	if _, err := parseHardware(name); name == "" || err == nil {
		return errors.New("give it a name, such as office")
	}
	var c config.Computer
	for _, address := range addresses {
		if hardware, err := parseHardware(address); err == nil {
			c.Hardware = hardware.String()
			continue
		}
		looking, cancel := context.WithTimeout(ctx, 10*time.Second)
		found, err := net.DefaultResolver.LookupIP(looking, "ip4", address)
		cancel()
		if err != nil || len(found) == 0 {
			return fmt.Errorf("couldn't find %s on this network", address)
		}
		c.Address = found[0].String()
	}
	if c.Hardware == "" {
		hardware, err := askHardware(ctx, c.Address)
		if err != nil {
			return err
		}
		c.Hardware = hardware.String()
	}
	if err := config.SaveComputer(name, c); err != nil {
		return err
	}
	fmt.Fprintf(out, "Saved %s (%s). To turn it on: sef wake %s\n", name, c.Hardware, quoted(name))
	return nil
}

// askHardware gets a computer to answer, so that this one learns its hardware address.
func askHardware(ctx context.Context, address string) (net.HardwareAddr, error) {
	if address == localAddress() {
		return nil, errors.New("that's this computer. Save the address of the other one")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	answered := answers(ctx, address) // some don't answer but still give away their address
	text, _ := neighbor(ctx, address)
	hardware, err := readHardware(text)
	switch {
	case err == nil:
		return hardware, nil
	case answered:
		// Newer Macs only tell apps that may look at the local network. Someone behind a
		// router looks the same.
		return nil, fmt.Errorf("%s is on, but this computer won't say what its hardware address is. Run this on that computer to see it: sef wake --this", address)
	}
	return nil, fmt.Errorf("couldn't reach %s. It has to be on, and on the same network as this computer", address)
}

func wake(ctx context.Context, out io.Writer, name string, c config.Computer, noWait bool) error {
	hardware, err := parseHardware(c.Hardware)
	if err != nil {
		return fmt.Errorf("%s has no usable hardware address: %q", name, c.Hardware)
	}
	if c.Address != "" && !noWait && answers(ctx, c.Address) {
		fmt.Fprintf(out, "%s is already on.\n", name)
		return nil
	}
	if err := sendWake(hardware, wakeTargets()); err != nil {
		return err
	}
	fmt.Fprintf(out, "Asked %s to wake up.\n", name)
	if c.Address == "" || noWait {
		return nil
	}
	fmt.Fprintln(out, "Waiting for it to answer. Press Ctrl+C to stop waiting.")
	start := time.Now()
	for time.Since(start) < wakeWait && ctx.Err() == nil {
		if answers(ctx, c.Address) {
			fmt.Fprintf(out, "It's on. That took %s.\n", count(max(1, int(time.Since(start).Seconds())), "second"))
			return nil
		}
		// The first call can get lost while the network card is half asleep.
		_ = sendWake(hardware, wakeTargets())
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	fmt.Fprintln(out, "It hasn't answered yet. It may still be starting, and some computers never answer this\n"+
		"kind of question, which includes most with Windows. If it stayed off, run sef wake --this on\nit to see whether it can be woken.")
	return nil
}

// parseHardware reads an address such as 3c:22:fb:01:02:03, 3C-22-FB-01-02-03, or the way
// Macs shorten it: 3c:22:fb:1:2:3.
func parseHardware(text string) (net.HardwareAddr, error) {
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == ':' || r == '-' })
	if len(parts) != 6 {
		return nil, errors.New("not a hardware address")
	}
	var address net.HardwareAddr
	for _, part := range parts {
		n, err := strconv.ParseUint(part, 16, 8)
		if err != nil || len(part) > 2 {
			return nil, errors.New("not a hardware address")
		}
		address = append(address, byte(n))
	}
	hidden := net.HardwareAddr{2, 0, 0, 0, 0, 0}                                                    // what a Mac says when it won't tell
	if bytes.Equal(address, make([]byte, 6)) || bytes.Equal(address, hidden) || address[0]&1 == 1 { // the last is a whole group
		return nil, errors.New("not a computer's hardware address")
	}
	return address, nil
}

// readHardware finds the address in what the system says about a neighbor.
func readHardware(text string) (net.HardwareAddr, error) {
	return parseHardware(regexp.MustCompile(`\b[0-9a-fA-F]{1,2}([:-][0-9a-fA-F]{1,2}){5}\b`).FindString(text))
}

// wakePacket is what a sleeping network card listens for: six times 255, then its own
// address 16 times.
func wakePacket(hardware net.HardwareAddr) []byte {
	return append(bytes.Repeat([]byte{0xFF}, 6), bytes.Repeat(hardware, 16)...)
}

// wakeTarget is everyone on one network, reached from this computer's address there.
type wakeTarget struct{ from, to *net.UDPAddr }

func wakeTargets() []wakeTarget {
	var targets []wakeTarget
	cards, _ := net.Interfaces()
	for _, card := range cards {
		if card.Flags&net.FlagUp == 0 || card.Flags&net.FlagBroadcast == 0 || card.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := card.Addrs()
		for _, a := range addresses {
			if network, ok := a.(*net.IPNet); ok {
				if everyone := broadcast(network); everyone != nil {
					targets = append(targets, wakeTarget{&net.UDPAddr{IP: network.IP}, &net.UDPAddr{IP: everyone, Port: 9}})
				}
			}
		}
	}
	return targets
}

// broadcast is the address that reaches everyone on a network, such as 192.168.1.255.
func broadcast(network *net.IPNet) net.IP {
	ip := network.IP.To4()
	if ones, bits := network.Mask.Size(); ip == nil || bits != 32 || ones > 30 || ip.IsLinkLocalUnicast() {
		return nil
	}
	everyone := make(net.IP, 4)
	for i := range everyone {
		everyone[i] = ip[i] | ^network.Mask[i]
	}
	return everyone
}

// sendWake is fine as long as it gets out on one network.
func sendWake(hardware net.HardwareAddr, targets []wakeTarget) error {
	if len(targets) == 0 {
		return errors.New("this computer isn't connected to a network")
	}
	var errs []error
	for _, t := range targets {
		conn, err := net.DialUDP("udp4", t.from, t.to)
		if err == nil {
			_, err = conn.Write(wakePacket(hardware))
			conn.Close()
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) == len(targets) {
		return fmt.Errorf("couldn't send it: %w", errors.Join(errs...))
	}
	return nil
}

// showThis is for the computer that will be woken.
func showThis(ctx context.Context, out io.Writer) error {
	card, address := thisCard()
	if card == nil {
		return errors.New("this computer isn't connected to a network")
	}
	if _, err := parseHardware(card.HardwareAddr.String()); err != nil {
		return errors.New("this computer won't say what its hardware address is. Look for the MAC address in its network settings: sef open network")
	}
	found := []finding{{Name: "Address", Value: address, Status: info}, {Name: "Hardware", Value: card.HardwareAddr.String(), Status: info}}
	able, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	found = append(found, canBeWoken(able, *card))
	printFindings(out, found)
	fmt.Fprintf(out, "\nOn the other computer, save this one with: sef wake --save office %s %s\n", card.HardwareAddr, address)
	return nil
}

// thisCard is the network card in use.
func thisCard() (*net.Interface, string) {
	address := localAddress()
	cards, _ := net.Interfaces()
	for _, card := range cards {
		addresses, _ := card.Addrs()
		for _, a := range addresses {
			if network, ok := a.(*net.IPNet); ok && address != "" && network.IP.String() == address && len(card.HardwareAddr) == 6 {
				return &card, address
			}
		}
	}
	return nil, ""
}

func judgeWake(on bool, advice string) finding {
	if on {
		return finding{Name: "Can be woken", Value: "Yes, while it's asleep"}
	}
	return finding{Name: "Can be woken", Value: "No, that's turned off", Status: warn, Advice: advice}
}
