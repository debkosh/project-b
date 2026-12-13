"""Certificates that fail, made per run, and a local server that presents them, so the drivers'
certificate checks need no public host (docs/cert-error-page.md).

Two cases give Chromium's "not from an authority this device trusts" whatever the device
trusts, so they need nothing from the engine:

- self-signed.certs.test: a certificate that signs itself;
- untrusted-root.certs.test: a certificate from a root made for this run, which nothing trusts.

An expired certificate or one for another name would read as untrusted too, from a root
nobody trusts: Chromium puts an untrusted authority before both (net/cert/cert_status_flags.cc),
so those two stay on badssl.com's public hosts, whose roots the device does trust.

The names are under .test (RFC 6761), not .local: Chromium words a self-signed certificate on
a .local name or a private address as its own case, ERR_CERT_SELF_SIGNED_LOCAL_NETWORK.

    certs = test_certs.make(folder)          # {name: (cert.pem, key.pem)}
    port = test_certs.https(certs)           # the desktop: --host-resolver-rules maps the names
    port = test_certs.proxy(certs)           # a phone: its proxy, through adb reverse
"""

import http.server
import os
import socket
import socketserver
import ssl
import subprocess
import threading

SELF_SIGNED = "self-signed.certs.test"
UNTRUSTED_ROOT = "untrusted-root.certs.test"
NAMES = (SELF_SIGNED, UNTRUSTED_ROOT)
PAGE = b"<!doctype html><title>A test certificate</title><p>A page behind a test certificate."
# Pages of a path's own, as a part sets them: the proxy answers a path not here with PAGE.
PATHS = {}


def _openssl(*args):
    subprocess.run(["openssl", *args], check=True, capture_output=True)


def make(folder):
    """Makes this run's certificates in folder: the self-signed one, and a root with a
    certificate under it. Each is for its name alone and lasts a day."""
    os.makedirs(folder, exist_ok=True)
    p = lambda name: os.path.join(folder, name)
    _openssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
             "-subj", "/CN=" + SELF_SIGNED, "-addext", "subjectAltName=DNS:" + SELF_SIGNED,
             "-keyout", p("self-signed.key"), "-out", p("self-signed.pem"))
    _openssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
             "-subj", "/CN=Project B Test Untrusted Root", "-addext", "basicConstraints=critical,CA:TRUE",
             "-addext", "keyUsage=critical,keyCertSign,cRLSign",
             "-keyout", p("root.key"), "-out", p("root.pem"))
    _openssl("req", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=" + UNTRUSTED_ROOT,
             "-keyout", p("untrusted-root.key"), "-out", p("untrusted-root.csr"))
    with open(p("untrusted-root.ext"), "w") as f:
        f.write("subjectAltName=DNS:%s\nbasicConstraints=CA:FALSE\nextendedKeyUsage=serverAuth\n" % UNTRUSTED_ROOT)
    _openssl("x509", "-req", "-in", p("untrusted-root.csr"), "-CA", p("root.pem"), "-CAkey", p("root.key"),
             "-CAcreateserial", "-days", "1", "-extfile", p("untrusted-root.ext"), "-out", p("untrusted-root.leaf.pem"))
    # The server sends the root after its certificate, as a real site sends its chain.
    with open(p("untrusted-root.pem"), "w") as f:
        f.write(open(p("untrusted-root.leaf.pem")).read() + open(p("root.pem")).read())
    return {SELF_SIGNED: (p("self-signed.pem"), p("self-signed.key")),
            UNTRUSTED_ROOT: (p("untrusted-root.pem"), p("untrusted-root.key"))}


def context(certs):
    """A server context that presents the certificate for the name the browser asks for (SNI)."""
    contexts = {}
    for name, (cert, key) in certs.items():
        c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        c.load_cert_chain(cert, key)
        contexts[name] = c
    first = contexts[NAMES[0]]

    def pick(conn, name, _):
        if name in contexts:
            conn.context = contexts[name]

    first.sni_callback = pick
    return first


class _Page(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(PAGE)))
        self.end_headers()
        self.wfile.write(PAGE)

    def log_message(self, *a):
        pass


class _Server(http.server.ThreadingHTTPServer):
    daemon_threads = True

    def handle_error(self, request, client_address):
        # A browser that refuses the certificate drops the handshake: that is the test.
        pass


def https(certs):
    """An HTTPS server on 127.0.0.1 for the test names; returns its port."""
    server = _Server(("127.0.0.1", 0), _Page)
    server.socket = context(certs).wrap_socket(server.socket, server_side=True, do_handshake_on_connect=False)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server.server_port


def proxy(certs):
    """A proxy on 127.0.0.1 that answers CONNECT for the test names itself, with their
    certificates, and refuses every other host; returns its port. A phone takes no switches, so
    its own proxy setting, through adb reverse, brings it the names."""
    ctx = context(certs)

    class Tunnel(socketserver.StreamRequestHandler):
        def handle(self):
            line = self.rfile.readline().decode("latin-1").split()
            while self.rfile.readline() not in (b"\r\n", b"\n", b""):
                pass
            host = line[1].rsplit(":", 1)[0] if len(line) > 1 and line[0] == "CONNECT" else ""
            if host not in certs:
                self.wfile.write(b"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
                return
            self.wfile.write(b"HTTP/1.1 200 Connection established\r\n\r\n")
            self.wfile.flush()
            try:
                tls = ctx.wrap_socket(self.connection, server_side=True)
                tls.settimeout(10)
                request = b""
                while b"\r\n\r\n" not in request:
                    got = tls.recv(4096)
                    if not got:
                        return
                    request += got
                path = request.split(b" ", 2)[1].split(b"?")[0].decode("latin-1") if request.count(b" ") >= 2 else "/"
                page = PATHS.get(path, PAGE)
                tls.sendall(b"HTTP/1.1 200 OK\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n" % len(page) + page)
                tls.close()
            except (ssl.SSLError, OSError):
                # The browser refused the certificate: that is the test.
                pass

    class Server(socketserver.ThreadingTCPServer):
        daemon_threads = True
        allow_reuse_address = True

    server = Server(("127.0.0.1", 0), Tunnel)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server.server_address[1]


if __name__ == "__main__":
    # A check of this file on its own: each name presents its own certificate, the self-signed
    # one is its own issuer, and the other's issuer is the run's root.
    import sys
    import tempfile
    folder = tempfile.mkdtemp(prefix="pb-certs-")
    certs = make(folder)
    port = https(certs)
    bad = 0
    for name in NAMES:
        c = ssl.create_default_context()
        c.check_hostname = False
        c.verify_mode = ssl.CERT_NONE
        with socket.create_connection(("127.0.0.1", port), timeout=10) as s, c.wrap_socket(s, server_hostname=name) as t:
            der = t.getpeercert(binary_form=True)
        pem = ssl.DER_cert_to_PEM_cert(der)
        out = subprocess.run(["openssl", "x509", "-noout", "-subject", "-issuer", "-ext", "subjectAltName"],
                             input=pem, capture_output=True, text=True).stdout
        want_issuer = name if name == SELF_SIGNED else "Project B Test Untrusted Root"
        ok = ("DNS:" + name) in out and ("issuer=CN=" + want_issuer) in out.replace(" = ", "=")
        print(("ok   " if ok else "FAIL ") + name + " presents its own certificate, issued by " + want_issuer + ("" if ok else " -> " + out))
        bad += not ok
    pport = proxy(certs)
    with socket.create_connection(("127.0.0.1", pport), timeout=10) as s:
        s.sendall(b"CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
        refused = s.recv(100).startswith(b"HTTP/1.1 403")
    print(("ok   " if refused else "FAIL ") + "the proxy refuses any other host")
    bad += not refused
    with socket.create_connection(("127.0.0.1", pport), timeout=10) as s:
        s.sendall(b"CONNECT %s:443 HTTP/1.1\r\n\r\n" % UNTRUSTED_ROOT.encode())
        s.recv(100)
        c = ssl.create_default_context()
        c.check_hostname = False
        c.verify_mode = ssl.CERT_NONE
        with c.wrap_socket(s, server_hostname=UNTRUSTED_ROOT) as t:
            t.sendall(b"GET / HTTP/1.1\r\nHost: %s\r\n\r\n" % UNTRUSTED_ROOT.encode())
            body = t.recv(4096)
    served = PAGE in body
    print(("ok   " if served else "FAIL ") + "and tunnels a test name to its page, with its certificate")
    bad += not served
    print("all passed" if not bad else "%d failed" % bad)
    sys.exit(1 if bad else 0)
