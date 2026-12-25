package cmd

import (
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/spf13/cobra"
)

// These are what a 2024 MacBook Pro with an M4 chip gets, so that it scores 1000. A
// change to any test needs new ones, and makes old scores useless for comparing.
const (
	scoreOneCore   = 580    // rounds of work a second
	scoreAllCores  = 3300   // the same, on every core at once
	scoreMemory    = 2.3e10 // bytes copied a second
	scoreDiskWrite = 2e9    // bytes a second
	scoreDiskRead  = 2.15e8 // bytes a second, in small pieces from all over
	scoreFileSize  = 256 << 20
	scorePiece     = 16 << 10
)

// scoreTime is how long each try runs, and the best of scoreTries counts, because other
// programs can only slow one down. A test makes it shorter.
var scoreTime = 400 * time.Millisecond

const scoreTries = 6

func bestOf(try func() float64) float64 {
	best := 0.0
	for range scoreTries {
		best = max(best, try())
	}
	return best
}

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:   "score",
		Short: "Test how fast this computer is, and give it a score",
		Long: "Time the processor, memory and disk, and give one number for all of them. A 2024\n" +
			"MacBook Pro with an M4 chip scores 1000, and twice the score is twice as fast.\n\n" +
			"Takes about 12 seconds. Quit other apps first, and plug a laptop in, since many slow\n" +
			"down on battery. Run it before and after an upgrade to see what it did.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScore(cmd.Context(), cmd.OutOrStdout())
		},
	})
}

type scorePart struct {
	name string
	run  func(context.Context) (share float64, about string, err error) // a share of 1 scores 1000
}

func runScore(ctx context.Context, out io.Writer) error {
	busy, err := cpu.PercentWithContext(ctx, time.Second, false)
	if err != nil {
		return err
	}
	fmt.Fprint(out, "Testing. This takes about 12 seconds.\n\n")
	paint := ui.Painter{}
	if file, ok := out.(*os.File); ok {
		paint = ui.NewPainter(file)
	}
	var shares []float64
	for _, part := range []scorePart{
		{"One core", func(ctx context.Context) (float64, string, error) {
			rate := bestOf(func() float64 { return workRate(ctx, 1) })
			return rate / scoreOneCore, "most everyday things", nil
		}},
		{"All cores", func(ctx context.Context) (float64, string, error) {
			rate := bestOf(func() float64 { return workRate(ctx, runtime.NumCPU()) })
			return rate / scoreAllCores, count(runtime.NumCPU(), "core") + ", for video and other big jobs", nil
		}},
		{"Memory", func(ctx context.Context) (float64, string, error) {
			rate := bestOf(func() float64 { return memoryRate(ctx) })
			return rate / scoreMemory, speed(rate), nil
		}},
		{"Disk", func(ctx context.Context) (float64, string, error) {
			write, read, err := diskRate(ctx)
			return math.Sqrt(write / scoreDiskWrite * read / scoreDiskRead), fmt.Sprintf("writes %s, reads small pieces at %s", speed(write), speed(read)), err
		}},
	} {
		share, about, err := part.run(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("couldn't test the %s: %w", strings.ToLower(part.name), err)
		}
		shares = append(shares, share)
		filled := max(0, min(20, int(math.Round(share*20))))
		fmt.Fprintf(out, "%-10s %s%s %6.0f  %s\n", part.name, paint.Text("#3B82F6", strings.Repeat("█", filled)), strings.Repeat("░", 20-filled), share*1000, about)
	}
	total := typical(shares)
	fmt.Fprintf(out, "\nScore: %.0f. %s\n", total*1000, compareScore(total))
	if slowest := slices.Index(shares, slices.Min(shares)); shares[slowest] < total*0.6 {
		fmt.Fprintf(out, "The %s holds it back the most.\n", []string{"processor", "processor", "memory", "disk"}[slowest])
	}
	if busy[0] > 25 {
		fmt.Fprintf(out, "The processor was already %.0f%% busy, so the real score is higher. Quit some apps and try again.\n", busy[0])
	}
	return nil
}

// typical is the average that treats twice as fast and half as fast alike, so one very
// fast part can't hide a slow one.
func typical(shares []float64) float64 {
	sum := 0.0
	for _, s := range shares {
		sum += math.Log(max(s, 1e-6))
	}
	return math.Exp(sum / float64(len(shares)))
}

func compareScore(share float64) string {
	const other = "a 2024 MacBook Pro (M4)"
	switch {
	case share > 1.05:
		return fmt.Sprintf("That's %.1f times as fast as %s.", share, other)
	case share >= 0.95:
		return "That's about as fast as " + other + "."
	}
	return fmt.Sprintf("That's %.0f%% as fast as %s, which scores 1000.", share*100, other)
}

// workRate is how many rounds of work this many cores finish in a second.
func workRate(ctx context.Context, cores int) float64 {
	rounds := make([]int, cores)
	var wait sync.WaitGroup
	start := time.Now()
	for i := range cores {
		wait.Go(func() {
			w := newWork()
			for time.Since(start) < scoreTime && ctx.Err() == nil {
				w.round()
				rounds[i]++
			}
		})
	}
	wait.Wait()
	total := 0
	for _, n := range rounds {
		total += n
	}
	return float64(total) / time.Since(start).Seconds()
}

// work is a mix of what programs do: packing text, putting things in order, and math.
type work struct {
	text       []byte
	numbers    []int
	sorted     []int
	a, b, c    [64][64]float64
	compressor *flate.Writer
}

func newWork() *work {
	random := rand.New(rand.NewPCG(1, 2)) // the same every time
	w := &work{numbers: random.Perm(20_000), sorted: make([]int, 20_000)}
	words := strings.Fields("the quick brown fox jumps over a lazy dog while seven wizards quietly fix broken laptops")
	for len(w.text) < 128<<10 {
		w.text = append(append(w.text, words[random.IntN(len(words))]...), ' ')
	}
	for i := range 64 {
		for j := range 64 {
			w.a[i][j], w.b[i][j] = random.Float64(), random.Float64()
		}
	}
	w.compressor, _ = flate.NewWriter(io.Discard, 6)
	return w
}

func (w *work) round() {
	w.compressor.Reset(io.Discard)
	w.compressor.Write(w.text)
	w.compressor.Close()
	copy(w.sorted, w.numbers)
	slices.Sort(w.sorted)
	for range 4 {
		for i := range 64 {
			for j := range 64 {
				sum := 0.0
				for k := range 64 {
					sum += w.a[i][k] * w.b[k][j]
				}
				w.c[i][j] = sum
			}
		}
	}
}

func memoryRate(ctx context.Context) float64 {
	const size = 64 << 20 // far more than a processor keeps to itself
	from, to := bytes.Repeat([]byte{1}, size), bytes.Repeat([]byte{2}, size)
	var copied int64
	start := time.Now()
	for time.Since(start) < scoreTime && ctx.Err() == nil {
		copied += int64(copy(to, from))
	}
	return float64(copied) / time.Since(start).Seconds()
}

func diskRate(ctx context.Context) (write, read float64, err error) {
	// The cache folder is on the real disk. The one for temporary files may be in memory.
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, 0, err
	}
	dir, err := os.MkdirTemp(home, ".sef-score-")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "test")
	block := alignedBlock(4 << 20)
	random := rand.New(rand.NewPCG(3, 4))
	for i := range block {
		block[i] = byte(random.Uint32()) // some disks pack repeating data
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, 0, err
	}
	skipCache(file)
	start := time.Now()
	written := 0
	// A slow disk gets to stop early.
	for written < scoreFileSize && time.Since(start) < 20*scoreTime && err == nil && ctx.Err() == nil {
		var n int
		n, err = file.Write(block)
		written += n
	}
	err = errors.Join(err, file.Sync())
	write = float64(written) / time.Since(start).Seconds()
	dropCache(file)
	if err = errors.Join(err, file.Close()); err != nil {
		return 0, 0, err
	}

	if file, err = openUncached(path); err != nil {
		return 0, 0, err
	}
	defer file.Close()
	piece := alignedBlock(scorePiece)
	read = bestOf(func() float64 {
		total := 0
		start := time.Now()
		for time.Since(start) < scoreTime && ctx.Err() == nil && err == nil {
			var n int
			n, err = file.ReadAt(piece, int64(random.IntN(written/scorePiece))*scorePiece)
			total += n
		}
		return float64(total) / time.Since(start).Seconds()
	})
	return write, read, err
}

// alignedBlock starts where a disk page does, which Windows insists on when it skips
// its cache.
func alignedBlock(size int) []byte {
	const page = 4096
	data := make([]byte, size+page)
	skip := (page - int(uintptr(unsafe.Pointer(&data[0]))%page)) % page
	return data[skip : skip+size : skip+size]
}
