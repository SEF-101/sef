package cmd

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

// speechFile is a download that must be exactly this.
type speechFile struct {
	name, url, sha256 string
	size              int64
}

const (
	speechModels   = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"
	speechPrograms = "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/"
)

// Whisper is a free speech reader from OpenAI. These are its lessons, shrunk to run on
// ordinary computers.
var (
	normalModel = speechFile{"ggml-small-q5_1.bin", speechModels + "ggml-small-q5_1.bin",
		"ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb", 190_085_487}
	bestModel = speechFile{"ggml-large-v3-turbo-q5_0.bin", speechModels + "ggml-large-v3-turbo-q5_0.bin",
		"394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2", 574_041_195}
)

// speechProgram is what runs Whisper. On a Mac it comes from Homebrew instead.
var speechProgram = map[string]speechFile{
	"windows/amd64": {"whisper-bin-x64.zip", speechPrograms + "whisper-bin-x64.zip",
		"ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b", 9_168_428},
	"windows/arm64": {"whisper-bin-win-cpu-arm64.zip", speechPrograms + "whisper-bin-win-cpu-arm64.zip",
		"4e522946827dcbc517d3cd7ee8d6cfe760e8143076924ac8513622694aa3ccfd", 4_379_517},
	"linux/amd64": {"whisper-bin-ubuntu-x64.tar.gz", speechPrograms + "whisper-bin-ubuntu-x64.tar.gz",
		"a6199027fe5b4239c84171d2bca4c0ff44ec86a515494d5a39b237b212d429bd", 10_413_708},
	"linux/arm64": {"whisper-bin-ubuntu-arm64.tar.gz", speechPrograms + "whisper-bin-ubuntu-arm64.tar.gz",
		"da2e86ac058e1db0281167355428665b82c0d92e4506d186a3894bec55ceefef", 4_623_550},
}

var soundTypes = []string{".m4a", ".mp3", ".wav", ".aac", ".aiff", ".aif", ".caf", ".flac", ".ogg", ".oga", ".opus", ".amr", ".wma"}

func init() {
	var best, subtitles, yes bool
	var language string

	cmd := &cobra.Command{
		Use:   "transcribe <recording>...",
		Short: "Write down what's said in a recording or video",
		Long: "Turn speech into text, and save it next to each recording. It all happens on this\n" +
			"computer, and nothing is uploaded.\n\n" +
			"The first time, it downloads a speech model (" + ui.Size(normalModel.size) + "). --best uses a bigger one\n" +
			"(" + ui.Size(bestModel.size) + ") that is slower but makes fewer mistakes. Check names and numbers, since\n" +
			"either can mishear.",
		Example: "  sef transcribe meeting.m4a\n  sef transcribe lecture.mp4 --subtitles\n  sef transcribe interview.mp3 --language es",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !regexp.MustCompile(`^[a-z]{2,4}$`).MatchString(language) {
				return errors.New("--language takes a short code, such as en, es or fr")
			}
			files := expandFiles(args)
			for _, path := range files {
				if _, err := statFile(path); err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				if ext := strings.ToLower(filepath.Ext(path)); !slices.Contains(soundTypes, ext) && !slices.Contains(videoTypes, ext) {
					return fmt.Errorf("%s: this isn't a recording or video that sef knows", path)
				}
			}
			out := cmd.OutOrStdout()
			model := normalModel
			if best {
				model = bestModel
			}
			program, modelPath, err := readySpeech(cmd.Context(), cmd.InOrStdin(), out, model, yes)
			if err != nil || program == "" {
				return err
			}
			var errs []error
			for _, path := range files {
				if err := transcribeFile(cmd.Context(), out, program, modelPath, path, language, subtitles); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", path, err))
				}
			}
			return errors.Join(errs...)
		},
	}
	cmd.Flags().BoolVar(&best, "best", false, "use the bigger speech model, which is slower and makes fewer mistakes")
	cmd.Flags().BoolVarP(&subtitles, "subtitles", "s", false, "make subtitles (SRT) instead of plain text")
	cmd.Flags().StringVarP(&language, "language", "l", "auto", "the language spoken, such as en or es, if it guesses wrong")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "download what's missing without asking")
	rootCmd.AddCommand(cmd)
}

// speechDir holds the downloads. sef uninstall removes it.
func speechDir() (string, error) {
	dir, err := os.UserCacheDir()
	return filepath.Join(dir, "sef", "speech"), err
}

// readySpeech finds what's needed, and offers to download what isn't here yet. No program
// and no error means the person said no.
func readySpeech(ctx context.Context, in io.Reader, out io.Writer, model speechFile, yes bool) (program, modelPath string, err error) {
	dir, err := speechDir()
	if err != nil {
		return "", "", err
	}
	modelPath = filepath.Join(dir, model.name)
	program = findSpeechProgram(dir)
	archive, known := speechProgram[runtime.GOOS+"/"+runtime.GOARCH]
	if program == "" && runtime.GOOS != "darwin" && !known {
		return "", "", errors.New("the speech program isn't made for this kind of computer")
	}
	_, missing := os.Stat(modelPath)
	if program != "" && missing == nil {
		return program, modelPath, nil
	}
	fmt.Fprintln(out, "This needs, only once:")
	if program == "" && runtime.GOOS == "darwin" {
		fmt.Fprintln(out, "  Whisper, a free speech reader, from Homebrew")
	} else if program == "" {
		fmt.Fprintf(out, "  Whisper, a free speech reader (%s)\n", ui.Size(archive.size))
	}
	if missing != nil {
		fmt.Fprintf(out, "  A speech model for it (%s)\n", ui.Size(model.size))
	}
	if !yes && !ui.Confirm(in, out, "Download?") {
		fmt.Fprintln(out, "Nothing was downloaded.")
		return "", "", nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	if program == "" {
		if runtime.GOOS == "darwin" {
			err = installSpeechProgram(ctx, in, out, yes)
		} else {
			err = downloadSpeechProgram(ctx, dir, archive)
		}
		if err != nil {
			return "", "", fmt.Errorf("couldn't get the speech reader: %w", err)
		}
		if program = findSpeechProgram(dir); program == "" {
			return "", "", errors.New("the speech reader was installed, but sef can't find it")
		}
	}
	if missing != nil {
		if err := downloadFile(ctx, model, modelPath, "Speech model"); err != nil {
			return "", "", fmt.Errorf("couldn't get the speech model: %w", err)
		}
	}
	return program, modelPath, nil
}

func findSpeechProgram(dir string) string {
	const name = "whisper-cli"
	if runtime.GOOS == "darwin" {
		// A terminal that was already open doesn't know about Homebrew's folder yet.
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
			if path := filepath.Join(dir, name); isFile(path) {
				return path
			}
		}
	} else {
		path := filepath.Join(dir, "whisper", name)
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
		if isFile(path) {
			return path
		}
	}
	path, _ := exec.LookPath(name)
	return path
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func installSpeechProgram(ctx context.Context, in io.Reader, out io.Writer, yes bool) error {
	if err := prepareInstaller(ctx, in, out, yes); err != nil {
		return err
	}
	fmt.Fprintln(out, "Installing Whisper. This can take a few minutes.")
	return installApp(ctx, setupApp{name: "Whisper", brew: "whisper.cpp", command: "whisper-cli"})
}

func downloadSpeechProgram(ctx context.Context, dir string, archive speechFile) error {
	work, err := os.MkdirTemp(dir, "new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	packed, unpacked := filepath.Join(work, archive.name), filepath.Join(work, "whisper")
	if err := downloadFile(ctx, archive, packed, "Speech reader"); err != nil {
		return err
	}
	if err := os.Mkdir(unpacked, 0o755); err != nil {
		return err
	}
	if err := unpackSpeech(packed, unpacked); err != nil {
		return err
	}
	final := filepath.Join(dir, "whisper")
	os.RemoveAll(final) // only there when an earlier try was cut short
	return os.Rename(unpacked, final)
}

// unpackSpeech takes out the program and the parts it loads, and leaves the rest.
func unpackSpeech(packed, dir string) error {
	wanted := func(name string) bool {
		return strings.HasPrefix(name, "whisper-cli") || strings.HasSuffix(name, ".dll") || strings.Contains(name, ".so")
	}
	save := func(name string, from io.Reader) error {
		file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(file, from)
		return errors.Join(err, file.Close())
	}
	if strings.HasSuffix(packed, ".zip") {
		z, err := zip.OpenReader(packed)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			name := baseName(f.Name)
			if !f.Mode().IsRegular() || !wanted(name) {
				continue
			}
			from, err := f.Open()
			if err != nil {
				return err
			}
			err = save(name, from)
			if err = errors.Join(err, from.Close()); err != nil {
				return err
			}
		}
		return nil
	}
	file, err := os.Open(packed)
	if err != nil {
		return err
	}
	defer file.Close()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	for files := tar.NewReader(unzipped); ; {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := baseName(header.Name)
		if !wanted(name) {
			continue
		}
		switch header.Typeflag {
		case tar.TypeReg:
			err = save(name, files)
		case tar.TypeSymlink:
			err = os.Symlink(baseName(header.Linkname), filepath.Join(dir, name))
		}
		if err != nil {
			return err
		}
	}
}

// baseName is the last part of a path, whichever way its slashes go.
func baseName(path string) string { return path[strings.LastIndexAny(path, `/\`)+1:] }

// downloadFile saves a file once all of it has arrived and is what it should be.
func downloadFile(ctx context.Context, file speechFile, path, label string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, file.url, nil)
	if err != nil {
		return err
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %s", answer.Status)
	}
	part, err := os.CreateTemp(filepath.Dir(path), "part-")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	sum := sha256.New()
	bar := ui.NewProgress(os.Stdout, label, file.size)
	_, err = io.Copy(io.MultiWriter(part, sum, bar), answer.Body)
	bar.Close()
	if err = errors.Join(err, part.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != file.sha256 {
		return fmt.Errorf("%s does not match its checksum, so it wasn't kept", file.name)
	}
	return os.Rename(part.Name(), path)
}

func transcribeFile(ctx context.Context, out io.Writer, program, model, path, language string, subtitles bool) error {
	dir, err := os.MkdirTemp("", "sef-transcribe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	fmt.Fprintln(out, "Listening to", path)
	sound, made := filepath.Join(dir, "sound.wav"), filepath.Join(dir, "done")
	if err := makeSound(ctx, path, dir, sound); err != nil {
		return err
	}
	kind := "txt"
	if subtitles {
		kind = "srt"
	}
	c := exec.CommandContext(ctx, program, "--model", model, "--file", sound, "--language", language, "--output-"+kind,
		"--output-file", made, "--print-progress", "--threads", strconv.Itoa(max(1, min(8, runtime.NumCPU()))))
	c.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Dir(program))
	said, err := c.StderrPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	last := followProgress(said, out)
	if err := c.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return speechProblem(err, last)
	}
	data, err := os.ReadFile(made + "." + kind)
	if err != nil {
		return fmt.Errorf("the speech reader made nothing: %s", last)
	}
	text := string(data)
	if !subtitles {
		text = cleanTranscript(text)
	}
	if strings.TrimSpace(text) == "" {
		fmt.Fprintln(out, "  No speech found.")
		return nil
	}
	if err := os.WriteFile(made+"."+kind, []byte(text), 0o600); err != nil {
		return err
	}
	saved, err := saveCopy(made+"."+kind, strings.TrimSuffix(path, filepath.Ext(path)))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "  Saved %s (%s)\n", saved, count(len(strings.Fields(text)), "word"))
	return nil
}

// followProgress shows how far along it is, and returns the last things the program said.
func followProgress(said io.Reader, out io.Writer) string {
	show := false
	if file, ok := out.(*os.File); ok {
		show = term.IsTerminal(file.Fd())
	}
	progress := regexp.MustCompile(`progress =\s*(\d+)%`)
	var recent []string
	lines := bufio.NewScanner(said)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if m := progress.FindStringSubmatch(lines.Text()); m != nil {
			if show {
				fmt.Fprintf(out, "\r  %3s%%", m[1])
			}
			continue
		}
		recent = append(recent, lines.Text())
		recent = recent[max(0, len(recent)-3):]
	}
	io.Copy(io.Discard, said) // a line too long to read must not leave it waiting
	if show {
		fmt.Fprint(out, "\r      \r")
	}
	return lastLines(strings.Join(recent, "\n"), 3)
}

func speechProblem(err error, said string) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && uint32(exit.ExitCode()) == 0xC0000135 {
		return errors.New("the speech reader needs a free part from Microsoft. Install it with: winget install Microsoft.VCRedist.2015+.x64")
	}
	if strings.Contains(said, "GLIBC") {
		return errors.New("the speech reader needs a newer Linux, such as Ubuntu 22.04 or Debian 12")
	}
	if strings.Contains(said, "libgomp") {
		return errors.New("the speech reader needs a small free part. Install it with: sudo apt install libgomp1")
	}
	return fmt.Errorf("the speech reader stopped: %s", strings.TrimSpace(said+"\n"+err.Error()))
}

// cleanTranscript drops the notes Whisper makes where nobody speaks, such as [BLANK_AUDIO].
func cleanTranscript(text string) string {
	note := regexp.MustCompile(`^(\[[^\]]*\]|\([^)]*\))$`)
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !note.MatchString(line) {
			kept = append(kept, line)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, "\n") + "\n"
}

// makeSound gets the sound out of a recording or video, the way Whisper wants it.
func makeSound(ctx context.Context, path, dir, sound string) error {
	path, err := filepath.Abs(path) // so a name starting with - isn't taken for an option
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		convert := func(from string) error {
			return exec.CommandContext(ctx, "afconvert", "-f", "WAVE", "-d", "LEI16@16000", "-c", "1", from, sound).Run()
		}
		if convert(path) == nil {
			return nil
		}
		// Videos need their sound taken out first.
		track := filepath.Join(dir, "track.m4a")
		if exec.CommandContext(ctx, "avconvert", "--source", path, "--preset", "PresetAppleM4A", "--output", track, "--replace").Run() == nil && convert(track) == nil {
			return nil
		}
		// ffmpeg knows more kinds.
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return errNoFFmpeg
	}
	text, err := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-y", "-i", path, "-vn", "-ar", "16000", "-ac", "1",
		"-c:a", "pcm_s16le", sound).CombinedOutput()
	if err != nil {
		return fmt.Errorf("couldn't get the sound out of this: %s", lastLines(string(text)+"\n"+err.Error(), 2))
	}
	return nil
}
