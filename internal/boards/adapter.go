package boards

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/safety"
)

// FlashRequest asks an adapter to load an SRAM bitstream into the FPGA.
type FlashRequest struct {
	Bitstream string // local path; must pass safety.CheckBitstream
	Port      string // serial port (USB mode)
	Persist   bool   // also write main.py so the bitstream loads on power-up
	OTAURL    string // Shrike-Fi Wi-Fi OTA endpoint; non-empty selects OTA mode
}

// BoardAdapter is implemented by every Shrike board.
type BoardAdapter interface {
	Info() Info
	// Flash loads the volatile SRAM bitstream into the FPGA.
	Flash(ctx context.Context, req FlashRequest, sink execx.Sink) error
	// InstallFirmware flashes Vicharak MicroPython onto the MCU.
	InstallFirmware(ctx context.Context, firmware, port string, sink execx.Sink) error
	// Probe reports whether the board on port runs MicroPython with the shrike module.
	Probe(ctx context.Context, port string) (bool, error)
}

// Tools used by adapters.
type Tools struct {
	MPRemote string
	Esptool  string
}

// New returns the adapter for a board id.
func New(id string, run execx.Runner, t Tools) (BoardAdapter, error) {
	info, err := Get(id)
	if err != nil {
		return nil, err
	}
	base := mcuAdapter{info: info, run: run, tools: t, http: &http.Client{Timeout: 60 * time.Second}}
	switch info.ID {
	case ShrikeFi:
		return &shrikeFi{base}, nil
	case ShrikeRP2350:
		return &shrikeRP2350{base}, nil
	default:
		return &shrikeLite{base}, nil
	}
}

// RemoteName is the file name used on the board's filesystem.
const RemoteName = safety.SRAMBitstream

// FlashScript is the MicroPython snippet that configures the FPGA.
func FlashScript(remote string) string {
	return fmt.Sprintf("import shrike\nshrike.flash(%q)\n", remote)
}

// MainPy is written to the board when --persist is set.
func MainPy(remote string) string {
	return "# main.py — written by shrike-tui: load the FPGA SRAM bitstream on every power-up\n" + FlashScript(remote)
}

type mcuAdapter struct {
	info  Info
	run   execx.Runner
	tools Tools
	http  *http.Client
}

func (m *mcuAdapter) Info() Info { return m.info }

func (m *mcuAdapter) mp(port string, args ...string) execx.Cmd {
	a := []string{}
	if port != "" {
		a = append(a, "connect", port)
	}
	return execx.Cmd{Name: m.tools.MPRemote, Args: append(a, args...)}
}

func (m *mcuAdapter) exec(ctx context.Context, c execx.Cmd, sink execx.Sink) error {
	if err := safety.CheckArgs(c.Name, c.Args); err != nil {
		return err
	}
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: "$ " + c.Display()})
	}
	return m.run.Run(ctx, c, sink)
}

// Flash implements USB flashing via mpremote: copy the .bin, run shrike.flash().
func (m *mcuAdapter) Flash(ctx context.Context, req FlashRequest, sink execx.Sink) error {
	if err := safety.CheckBitstream(req.Bitstream); err != nil {
		return err
	}
	if _, err := os.Stat(req.Bitstream); err != nil {
		return fmt.Errorf("bitstream: %w (run `shrike build` first)", err)
	}
	if req.OTAURL != "" {
		return fmt.Errorf("%s has no Wi-Fi; OTA flashing is only available on Shrike-Fi", m.info.Name)
	}
	if m.tools.MPRemote == "" {
		return errors.New("mpremote not found (`pipx install mpremote`; see `shrike doctor`)")
	}
	steps := []execx.Cmd{
		m.mp(req.Port, "cp", req.Bitstream, ":"+RemoteName),
		m.mp(req.Port, "exec", FlashScript(RemoteName)),
	}
	if req.Persist {
		tmp, err := os.CreateTemp("", "shrike-main-*.py")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		tmp.WriteString(MainPy(RemoteName))
		tmp.Close()
		steps = append(steps, m.mp(req.Port, "cp", tmp.Name(), ":main.py"))
	}
	for _, s := range steps {
		if err := m.exec(ctx, s, sink); err != nil {
			return err
		}
	}
	if sink != nil {
		msg := "FPGA configured from SRAM bitstream (volatile: reloads on reset"
		if req.Persist {
			msg += " via main.py"
		} else {
			msg += " only if main.py loads it"
		}
		sink(execx.Line{Stream: execx.Info, Text: msg + ")"})
	}
	return nil
}

// Probe checks for MicroPython + the shrike module.
func (m *mcuAdapter) Probe(ctx context.Context, port string) (bool, error) {
	if m.tools.MPRemote == "" {
		return false, errors.New("mpremote not found")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := m.run.Output(ctx, m.mp(port, "exec", "import shrike; print('SHRIKE_OK')"))
	if strings.Contains(out, "SHRIKE_OK") {
		return true, nil
	}
	if err == nil || strings.Contains(out, "ImportError") || strings.Contains(out, "no module named") {
		return false, nil // MicroPython answered; the shrike module is missing
	}
	if ctx.Err() == context.DeadlineExceeded {
		return false, errors.New("the board did not answer within 10 s: press its reset button (or unplug and replug it) and probe again")
	}
	return false, ProbeError(out, err)
}

// ProbeError turns mpremote's output into an explanation of what to do.
func ProbeError(out string, err error) error {
	low := strings.ToLower(out)
	switch {
	case strings.Contains(low, "resource busy"), strings.Contains(low, "failed to access"),
		strings.Contains(low, "could not exclusively lock"), strings.Contains(low, "permission denied"):
		return errors.New("the serial port is in use by another program (a serial monitor, Thonny, screen, or another shrike). Close it and try again")
	case strings.Contains(low, "could not enter raw repl"):
		return errors.New("the board did not enter its REPL: a running program may be blocking it. Press reset (or unplug and replug) and try again")
	case strings.Contains(low, "no device found"), strings.Contains(low, "no such file or directory"):
		return errors.New("no board on that port any more: check the USB cable")
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return fmt.Errorf("%s (%v)", l, err)
		}
	}
	return err
}

// InstallFirmware for RP2040/RP2350: copy the .uf2 to the BOOTSEL drive.
func (m *mcuAdapter) InstallFirmware(ctx context.Context, firmware, _ string, sink execx.Sink) error {
	if !strings.HasSuffix(strings.ToLower(firmware), ".uf2") {
		return fmt.Errorf("%s firmware must be a .uf2 file", m.info.Name)
	}
	vol := BootVolume(m.info.BootVolume)
	if vol == "" {
		return fmt.Errorf("no %s drive found: hold BOOT, plug in USB-C, release BOOT, then retry", m.info.BootVolume)
	}
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: "copying " + filepath.Base(firmware) + " → " + vol})
	}
	return copyUF2(firmware, filepath.Join(vol, filepath.Base(firmware)))
}

func copyUF2(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	// the drive disconnects as soon as the RP2040 reboots; a close error after
	// a complete write is expected on some OSes.
	out.Close()
	return nil
}

type shrikeLite struct{ mcuAdapter }
type shrikeRP2350 struct{ mcuAdapter }

type shrikeFi struct{ mcuAdapter }

// Flash on Shrike-Fi supports USB (mpremote) and Wi-Fi OTA.
func (f *shrikeFi) Flash(ctx context.Context, req FlashRequest, sink execx.Sink) error {
	if req.OTAURL == "" {
		return f.mcuAdapter.Flash(ctx, req, sink)
	}
	if err := safety.CheckBitstream(req.Bitstream); err != nil {
		return err
	}
	return OTAUpload(ctx, f.http, req.OTAURL, req.Bitstream, req.Persist, sink)
}

// InstallFirmware on Shrike-Fi uses esptool at offset 0x0 (Vicharak docs).
func (f *shrikeFi) InstallFirmware(ctx context.Context, firmware, port string, sink execx.Sink) error {
	if f.tools.Esptool == "" {
		return errors.New("esptool not found (`pipx install esptool`)")
	}
	if port == "" {
		return errors.New("Shrike-Fi firmware flashing needs a serial port (--port)")
	}
	c := execx.Cmd{Name: f.tools.Esptool, Args: []string{"--chip", "esp32s3", "--port", port, "write_flash", "0x0", firmware}}
	return f.exec(ctx, c, sink)
}

// OTAUpload POSTs the bitstream (multipart field "file") to a Shrike-Fi
// running the receiver from `shrike ota-receiver`.
func OTAUpload(ctx context.Context, client *http.Client, url, bitstream string, persist bool, sink execx.Sink) error {
	if err := safety.CheckBitstream(bitstream); err != nil {
		return err
	}
	data, err := os.ReadFile(bitstream)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", RemoteName)
	if err != nil {
		return err
	}
	fw.Write(data)
	if persist {
		mw.WriteField("persist", "1")
	}
	mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: fmt.Sprintf("POST %s (%d bytes)", url, len(data))})
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("OTA upload: %w", err)
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("OTA upload: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	if sink != nil {
		sink(execx.Line{Stream: execx.Info, Text: "board: " + strings.TrimSpace(string(msg))})
	}
	return nil
}
