package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	textFromScreen = "it\nreads one that you copied with Windows+Shift+S."
	mostTextPixels = 2600 // the most that every version of Windows takes
)

func takePicture(ctx context.Context, in io.Reader, out io.Writer, path string) error {
	if err := askForPicture(in, out, "Press Windows+Shift+S and drag a box around the text."); err != nil {
		return err
	}
	var saved bool
	err := powershell(ctx, `
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$picture = [Windows.Forms.Clipboard]::GetImage()
if ($picture) { $picture.Save('`+strings.ReplaceAll(path, "'", "''")+`') }
ConvertTo-Json ([bool]$picture)`, &saved)
	if err == nil && !saved {
		err = errors.New("there's no picture on the clipboard")
	}
	return err
}

// recognizeText uses the reader that comes with Windows.
func recognizeText(ctx context.Context, path string) (string, error) {
	var found struct {
		Missing bool
		Lines   []string
	}
	// PowerShell can't wait for this kind of answer by itself, so ask .NET to.
	err := powershell(ctx, `
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
$null = [Windows.Storage.Streams.IRandomAccessStream, Windows.Storage.Streams, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics, ContentType = WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
$asTask = [WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and
  $_.GetParameters()[0].ParameterType.Name -eq ('IAsyncOperation' + [char]96 + '1') } | Select-Object -First 1
function Wait-For($what, $type) { $task = $asTask.MakeGenericMethod($type).Invoke($null, @($what)); $task.Wait(); $task.Result }
$reader = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if (-not $reader) {
  $language = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages | Select-Object -First 1
  if ($language) { $reader = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($language) }
}
if (-not $reader) { ConvertTo-Json @{ Missing = $true; Lines = @() } } else {
  $file = Wait-For ([Windows.Storage.StorageFile]::GetFileFromPathAsync('`+strings.ReplaceAll(path, "'", "''")+`')) ([Windows.Storage.StorageFile])
  $stream = Wait-For ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
  $decoder = Wait-For ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
  $bitmap = Wait-For ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
  $result = Wait-For ($reader.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
  $stream.Dispose()
  ConvertTo-Json @{ Missing = $false; Lines = @($result.Lines | ForEach-Object { $_.Text }) }
}`, &found)
	if err != nil {
		return "", fmt.Errorf("Windows couldn't read it: %w", err)
	}
	if found.Missing {
		return "", errors.New("Windows has no text reader for your language yet. Add one in Settings > Time & language > Language & region, under your language's options")
	}
	return strings.Join(found.Lines, "\n"), nil
}
