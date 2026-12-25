package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SEF-101/sef/internal/ui"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

func init() {
	var file string
	cmd := &cobra.Command{
		Use:   "text [picture]...",
		Short: "Copy the text out of a picture or part of the screen",
		Long: "Read the text in pictures, show it and copy it. Without a picture, " + textFromScreen + "\n\n" +
			"The reading happens on this computer, and nothing is uploaded. It works best on clear,\n" +
			"printed text. Check numbers and names.",
		Example: "  sef text\n  sef text receipt.jpg\n  sef text page1.png page2.png --out notes.txt",
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			dir, err := os.MkdirTemp("", "sef-text-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			files := expandFiles(args)
			if len(files) == 0 {
				if !term.IsTerminal(os.Stdin.Fd()) {
					return errors.New("name a picture, such as: sef text receipt.jpg")
				}
				shot := filepath.Join(dir, "screen.png")
				if err := takePicture(cmd.Context(), cmd.InOrStdin(), out, shot); err != nil {
					return err
				}
				files = []string{shot}
			}
			var pages []string
			for _, path := range files {
				text, err := textInPicture(cmd.Context(), path, dir)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				if text != "" {
					pages = append(pages, text)
				}
			}
			if len(pages) == 0 {
				fmt.Fprintln(out, "No text found.")
				return nil
			}
			text := strings.Join(pages, "\n\n")
			if file != "" {
				if err := saveNew(file, text+"\n"); err != nil {
					return err
				}
				fmt.Fprintln(out, "Saved", file)
				return nil
			}
			fmt.Fprintf(out, "%s\n\n", text)
			if err := ui.Copy(text); err != nil {
				fmt.Fprintf(out, "Couldn't copy it: %v\n", err)
				return nil
			}
			fmt.Fprintln(out, "Copied.")
			return nil
		},
	}
	cmd.Flags().StringVarP(&file, "out", "o", "", "save the text to this file instead of copying it")
	rootCmd.AddCommand(cmd)
}

func textInPicture(ctx context.Context, path, dir string) (string, error) {
	if _, err := statFile(path); err != nil {
		return "", err
	}
	if !slices.Contains(pictureTypes, strings.ToLower(filepath.Ext(path))) {
		return "", errors.New("sef can only read text in pictures, such as JPG, PNG or HEIC")
	}
	data, err := readPicture(ctx, path, dir)
	if err != nil {
		return "", err
	}
	// Upright, and a kind that every reader opens.
	if data, err = convertPicture(data, "png", mostTextPixels); err != nil {
		return "", err
	}
	ready := filepath.Join(dir, "ready.png")
	if err := os.WriteFile(ready, data, 0o600); err != nil {
		return "", err
	}
	text, err := recognizeText(ctx, ready)
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), err
}

// askForPicture waits while the person copies part of the screen.
func askForPicture(in io.Reader, out io.Writer, how string) error {
	fmt.Fprintf(out, "%s Then press Enter here. ", how)
	var one [1]byte
	for {
		n, err := in.Read(one[:])
		if n == 1 && one[0] == '\n' {
			return nil
		}
		if err != nil {
			return errors.New("no picture was taken")
		}
	}
}
