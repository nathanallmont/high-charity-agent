"""Stands in for a MeshCore radio on the serial port given: answers hello, then reports a packet every second."""
import os, select, sys, termios, time, tty

fd = os.open(sys.argv[1], os.O_RDWR | os.O_NOCTTY)
tty.setraw(fd, termios.TCSANOW)


def send(frame):
    os.write(fd, b">" + len(frame).to_bytes(2, "little") + frame)


HELLO, HEARD = bytes([5, 1]), bytes([0x88, 16, 0xB0, 0x09, 0]) + b"test"
answered, last = False, 0.0
while True:
    if select.select([fd], [], [], 0.2)[0]:
        try:
            data = os.read(fd, 512)
        except OSError:
            time.sleep(0.2)
            continue
        if b"hc-agent" in data:
            answered = True
            send(HELLO)
    if answered and time.time() - last > 1:
        last = time.time()
        send(HEARD)
