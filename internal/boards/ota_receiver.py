# ota_receiver.py — minimal Wi-Fi bitstream receiver for Shrike-Fi (MicroPython)
#
# Install once over USB:   mpremote cp ota_receiver.py :ota_receiver.py
# Start (or import from main.py):
#     import ota_receiver; ota_receiver.serve("<ssid>", "<password>")
# Then flash from your computer:
#     shrike flash --ota http://<board-ip>:8080/flash
#
# Only the volatile SRAM bitstream is accepted. It is saved as
# FPGA_bitstream_MCU.bin and loaded with shrike.flash().

import network, socket, time
import shrike

NAME = "FPGA_bitstream_MCU.bin"


def _connect(ssid, password):
    wlan = network.WLAN(network.STA_IF)
    wlan.active(True)
    if not wlan.isconnected():
        wlan.connect(ssid, password)
        for _ in range(40):
            if wlan.isconnected():
                break
            time.sleep(0.25)
    print("shrike OTA ready at http://%s:8080/flash" % wlan.ifconfig()[0])


def _read_headers(cl):
    headers = {}
    line = cl.readline()
    while True:
        h = cl.readline()
        if not h or h == b"\r\n":
            break
        k, _, v = h.decode().partition(":")
        headers[k.strip().lower()] = v.strip()
    return line, headers


def _handle(cl):
    line, headers = _read_headers(cl)
    if not line.startswith(b"POST"):
        cl.write(b"HTTP/1.0 405 Method Not Allowed\r\n\r\nPOST only")
        return
    length = int(headers.get("content-length", "0"))
    boundary = headers.get("content-type", "").split("boundary=")[-1].encode()
    body = b""
    while len(body) < length:
        chunk = cl.read(min(4096, length - len(body)))
        if not chunk:
            break
        body += chunk
    persist = b'name="persist"' in body
    start = body.find(b"\r\n\r\n", body.find(b'name="file"')) + 4
    end = body.find(b"\r\n--" + boundary, start)
    with open(NAME, "wb") as f:
        f.write(body[start:end])
    shrike.flash(NAME)
    if persist:
        with open("main.py", "w") as f:
            f.write("import shrike\nshrike.flash(%r)\n" % NAME)
    cl.write(b"HTTP/1.0 200 OK\r\n\r\nflashed %d bytes" % (end - start))


def serve(ssid, password, port=8080):
    _connect(ssid, password)
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("0.0.0.0", port))
    s.listen(1)
    while True:
        cl, _ = s.accept()
        try:
            _handle(cl)  # MicroPython sockets are streams (readline/read/write)
        except Exception as e:
            print("OTA error:", e)
        finally:
            cl.close()
