"""Compile the island and load its graph alongside the other manifest sections."""
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory


def build():
    with TemporaryDirectory() as tmp:
        data = Path(tmp) / "world.json"
        subprocess.run(["node", str(Path(__file__).with_name("island.mjs")), str(data)], check=True)
        return json.loads(data.read_text())
