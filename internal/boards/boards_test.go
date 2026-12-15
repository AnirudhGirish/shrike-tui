package boards

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AnirudhGirish/shrike-tui/internal/boards/pinmaps"
	"github.com/AnirudhGirish/shrike-tui/internal/execx"
	"github.com/AnirudhGirish/shrike-tui/internal/safety"
)

func bitstream(t *testing.T, name string) string {
	p := filepath.Join(t.TempDir(), name)
	os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644)
	return p
}

func TestRegistry(t *testing.T) {
	for _, id := range IDs() {
		b, err := Get(id)
		if err != nil || b.Firmware == "" || b.LEDPin != 7 {
			t.Fatalf("%s: %+v %v", id, b, err)
		}
		if _, err := pinmaps.Get(id); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := Get("lite"); b.ID != ShrikeLite || b.BridgeBits != 6 || !b.IsBridgePin(18) {
		t.Fatal("lite alias")
	}
	if b, _ := Get("fi"); b.BridgeBits != 4 || b.IsBridgePin(18) || b.FirmwareFmt != "esptool" {
		t.Fatal("fi")
	}
	if _, err := Get("arduino"); err == nil {
		t.Fatal("unknown board accepted")
	}
}

func TestUSBFlashFlow(t *testing.T) {
	f := &execx.Fake{}
	a, _ := New("shrike-lite", f, Tools{MPRemote: "mpremote"})
	bin := bitstream(t, safety.SRAMBitstream)
	if err := a.Flash(context.Background(), FlashRequest{Bitstream: bin, Port: "/dev/ttyACM0"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 2 {
		t.Fatalf("%d calls", len(f.Calls))
	}
	cp := strings.Join(f.Calls[0].Args, " ")
	ex := strings.Join(f.Calls[1].Args, " ")
	if cp != "connect /dev/ttyACM0 cp "+bin+" :FPGA_bitstream_MCU.bin" {
		t.Fatal(cp)
	}
	if !strings.Contains(ex, `shrike.flash("FPGA_bitstream_MCU.bin")`) {
		t.Fatal(ex)
	}
}

func TestPersistWritesMainPy(t *testing.T) {
	var mainPy string
	f := &execx.Fake{Handler: func(c execx.Cmd, _ execx.Sink) (string, error) {
		if n := len(c.Args); n >= 2 && c.Args[n-1] == ":main.py" {
			data, _ := os.ReadFile(c.Args[n-2])
			mainPy = string(data)
		}
		return "", nil
	}}
	a, _ := New("shrike-rp2350", f, Tools{MPRemote: "mpremote"})
	if err := a.Flash(context.Background(), FlashRequest{Bitstream: bitstream(t, "FPGA_bitstream_MCU.bin"), Persist: true}, nil); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 3 || !strings.Contains(mainPy, `shrike.flash("FPGA_bitstream_MCU.bin")`) {
		t.Fatalf("calls=%d main.py=%q", len(f.Calls), mainPy)
	}
	if strings.Contains(strings.Join(f.Calls[0].Args, " "), "connect") {
		t.Fatal("no port given: mpremote should auto-connect")
	}
}

func TestOTPBlocked(t *testing.T) {
	f := &execx.Fake{}
	for _, id := range IDs() {
		a, _ := New(id, f, Tools{MPRemote: "mpremote", Esptool: "esptool"})
		for _, name := range []string{"FPGA_bitstream_OTP.bin", "FPGA_bitstream_FLASH_MEM.bin"} {
			err := a.Flash(context.Background(), FlashRequest{Bitstream: bitstream(t, name)}, nil)
			if _, ok := err.(safety.ErrOTP); !ok {
				t.Fatalf("%s/%s: expected OTP lock, got %v", id, name, err)
			}
			err = a.Flash(context.Background(), FlashRequest{Bitstream: bitstream(t, name), OTAURL: "http://x"}, nil)
			if _, ok := err.(safety.ErrOTP); !ok && id == "shrike-fi" {
				t.Fatalf("OTA %s: expected OTP lock, got %v", name, err)
			}
		}
	}
	if len(f.Calls) != 0 {
		t.Fatalf("a command ran despite the OTP lock: %v", f.Calls)
	}
}

func TestOTAUpload(t *testing.T) {
	var gotName string
	var gotLen int
	var persist string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		data, _ := io.ReadAll(file)
		gotName, gotLen, persist = hdr.Filename, len(data), r.FormValue("persist")
		w.Write([]byte("flashed"))
	}))
	defer srv.Close()
	a, _ := New("shrike-fi", &execx.Fake{}, Tools{})
	err := a.Flash(context.Background(), FlashRequest{Bitstream: bitstream(t, "FPGA_bitstream_MCU.bin"), OTAURL: srv.URL + "/flash", Persist: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotName != "FPGA_bitstream_MCU.bin" || gotLen != 4 || persist != "1" {
		t.Fatalf("%s %d %q", gotName, gotLen, persist)
	}
	// OTA is refused on boards without Wi-Fi
	lite, _ := New("shrike-lite", &execx.Fake{}, Tools{MPRemote: "m"})
	if err := lite.Flash(context.Background(), FlashRequest{Bitstream: bitstream(t, "FPGA_bitstream_MCU.bin"), OTAURL: srv.URL}, nil); err == nil {
		t.Fatal("OTA accepted on Shrike Lite")
	}
	// server error propagates
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nope", 500) }))
	defer bad.Close()
	if err := a.Flash(context.Background(), FlashRequest{Bitstream: bitstream(t, "FPGA_bitstream_MCU.bin"), OTAURL: bad.URL}, nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestClassifyAndPick(t *testing.T) {
	ports := Classify([]Port{
		{Name: "/dev/cu.usbmodem1", VID: "2e8a", PID: "0005"},
		{Name: "/dev/cu.wchusbserial", VID: "1A86", PID: "55D4"},
		{Name: "/dev/cu.Bluetooth", VID: ""},
	})
	if ports[0].Board != ShrikeLite || ports[0].Role != RoleMicroPython || ports[1].Role != RoleUART {
		t.Fatalf("%+v", ports)
	}
	p, w := PickPort(ports, ShrikeLite, "")
	if p.Name != "/dev/cu.usbmodem1" || w != "" {
		t.Fatal(p, w)
	}
	p, w = PickPort(ports, ShrikeFi, "")
	if p.Role != RoleUART || !strings.Contains(w, "other USB-C port") {
		t.Fatalf("dual USB-C warning missing: %q", w)
	}
	ports = append(ports, Classify([]Port{{Name: "/dev/cu.usbmodem2", VID: "303A", PID: "1001"}})...)
	if p, w = PickPort(ports, ShrikeFi, ""); p.Role != RoleUSBJTAG || w != "" {
		t.Fatal(p, w)
	}
	if _, w = PickPort(nil, ShrikeLite, ""); !strings.Contains(w, "no shrike-lite") {
		t.Fatal(w)
	}
	if p, _ = PickPort(nil, ShrikeLite, "COM7"); p.Name != "COM7" {
		t.Fatal(p)
	}
}

func TestFirmwareRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fw.uf2" {
			w.Write([]byte("UF2DATA"))
			return
		}
		w.Write([]byte(`{"tag_name":"v1.0.0","assets":[
			{"name":"shrike-lite-micropython.uf2","browser_download_url":"` + "http://" + r.Host + `/fw.uf2","size":7},
			{"name":"shrike_micropython.uf2","browser_download_url":"x","size":1},
			{"name":"shrike-fi-micropython.bin","browser_download_url":"y","size":1}]}`))
	}))
	defer srv.Close()
	rel, err := FetchRelease(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range IDs() {
		b, _ := Get(id)
		if _, err := rel.FirmwareAsset(b); err != nil {
			t.Fatal(err)
		}
	}
	lite, _ := Get("shrike-lite")
	a, _ := rel.FirmwareAsset(lite)
	path, err := Download(context.Background(), srv.Client(), a, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "UF2DATA" {
		t.Fatal("download content")
	}
}

func TestInstallFirmwareGuards(t *testing.T) {
	lite, _ := New("shrike-lite", &execx.Fake{}, Tools{})
	if err := lite.InstallFirmware(context.Background(), "x.bin", "", nil); err == nil {
		t.Fatal("non-uf2 accepted")
	}
	f := &execx.Fake{}
	fi, _ := New("shrike-fi", f, Tools{Esptool: "esptool"})
	if err := fi.InstallFirmware(context.Background(), "fw.bin", "/dev/ttyUSB0", nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.Calls[0].Args, " "); got != "--chip esp32s3 --port /dev/ttyUSB0 write_flash 0x0 fw.bin" {
		t.Fatal(got)
	}
}

func TestProbe(t *testing.T) {
	f := &execx.Fake{Handler: func(c execx.Cmd, _ execx.Sink) (string, error) { return "SHRIKE_OK\n", nil }}
	a, _ := New("shrike-lite", f, Tools{MPRemote: "mpremote"})
	ok, err := a.Probe(context.Background(), "")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func TestOTAReceiverEmbedded(t *testing.T) {
	if !strings.Contains(OTAReceiver, "shrike.flash(NAME)") {
		t.Fatal("receiver script not embedded")
	}
}
