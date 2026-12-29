import os
import socket
import subprocess
import sys
import threading


def pump(source, sink):
    try:
        while data := source.recv(65536):
            sink.sendall(data)
    except OSError:
        pass
    for end in (source, sink):
        try:
            end.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass


def join(left, right):
    threading.Thread(target=pump, args=(left, right), daemon=True).start()
    pump(right, left)


def proxy(path, allowed):
    listener = socket.socket(socket.AF_UNIX)
    listener.bind(path)
    os.chmod(path, 0o666)
    listener.listen(64)

    def serve(client):
        head = b""
        while b"\r\n\r\n" not in head:
            part = client.recv(4096)
            if not part:
                return
            head += part
        method, target = head.split(b" ")[:2]
        target = target.decode()
        accepted = method == b"CONNECT" and target in allowed
        print("accepted" if accepted else "refused", method.decode(), target, flush=True)
        if not accepted:
            client.sendall(b"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
            client.close()
            return
        host, port = allowed[target].rsplit(":", 1)
        upstream = socket.create_connection((host, int(port)))
        client.sendall(b"HTTP/1.1 200 OK\r\n\r\n")
        join(client, upstream)

    while True:
        client, _ = listener.accept()
        threading.Thread(target=serve, args=(client,), daemon=True).start()


def inside(path, command):
    listener = socket.create_server(("127.0.0.1", 3128))

    def serve():
        while True:
            client, _ = listener.accept()
            upstream = socket.socket(socket.AF_UNIX)
            try:
                upstream.connect(path)
            except OSError:
                client.close()
                continue
            threading.Thread(target=join, args=(client, upstream), daemon=True).start()

    threading.Thread(target=serve, daemon=True).start()
    environment = dict(os.environ, HTTPS_PROXY="http://127.0.0.1:3128")
    sys.exit(subprocess.run(command, env=environment).returncode)


if sys.argv[1] == "proxy":
    proxy(sys.argv[2], dict(entry.split("=", 1) for entry in sys.argv[3:]))
else:
    inside(sys.argv[2], sys.argv[3:])
