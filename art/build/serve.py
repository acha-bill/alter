"""Serve the repository on localhost so art/preview.html can load the shipped files.
   python art/build/serve.py [port]"""
import sys
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


class Server(ThreadingHTTPServer):
    request_queue_size = 128  # The default of 5 drops connections when the page loads.


port = int(sys.argv[1]) if len(sys.argv) > 1 else 8099
root = Path(__file__).resolve().parent.parent.parent
print(f"http://localhost:{port}/art/preview.html")
Server(("127.0.0.1", port), partial(SimpleHTTPRequestHandler, directory=str(root))).serve_forever()
