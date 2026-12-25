#!/usr/bin/env python3
import os
import pathlib
import re
import socket
import subprocess
import tempfile
import time

HERE = pathlib.Path(__file__).resolve().parent

def command(port, text):
    with socket.create_connection(("127.0.0.1", port), timeout=5) as conn:
        conn.settimeout(5)
        conn.sendall((text + "\n").encode())
        return conn.makefile().readline().strip()

def endpoint(root, owner, process):
    deadline = time.monotonic() + 35
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"{owner}: simulator exited {process.returncode}")
        for folder in (root / "tmp").glob("*"):
            try:
                pid = int(folder.name)
                port = int((folder / "control.port").read_text())
                launch = (folder / "launch.info").read_text().splitlines()
                if f"owner={owner}" not in launch or not (folder / "first-frame").exists():
                    continue
                if re.search(rf"\bpid={pid}\b", command(port, "stats")):
                    return pid, port
            except (OSError, ValueError):
                continue
        time.sleep(.1)
    raise TimeoutError(owner)

def main():
    version = subprocess.check_output(["apksim", "--version"], text=True,
                                      env=dict(os.environ, TMPDIR="/tmp")).strip().split()[-1]
    apk = pathlib.Path(os.environ.get("APKSIM_E2E_APK", pathlib.Path.home() / "Library/Application Support/apksim" / f"testapp-{version}.apk")).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="apksim-native-view-", dir="/tmp") as tmp:
        base = pathlib.Path(tmp)
        root = base / "state"
        root.mkdir()
        binary = base / "check"
        subprocess.run(["clang", "-fobjc-arc", "-O2", "-framework", "Cocoa", "-framework", "QuartzCore",
                        "-framework", "IOSurface", "-lbsm", *[str(HERE / name) for name in ("check.m", "live.m", "surfaceclient.m")], "-o", str(binary)], check=True)
        env = dict(os.environ, APKSIM_HOME=str(root), TMPDIR="/tmp", APKSIM_NO_TRAIN="1")
        processes = []
        ready = []
        try:
            for index, device in enumerate(("phone", "1080x1920@1.5")):
                owner = f"surface-verify-{index}"
                log = (base / f"{owner}.log").open("wb")
                process = subprocess.Popen(["apksim", "--headless", "--control", "auto", "--no-network",
                                            "--device", device, "--data-slots", "surfaceverify", str(apk)],
                                           env=dict(env, APKSIM_OWNER=owner), stdout=log, stderr=subprocess.STDOUT)
                processes.append((process, log))
                ready.append(endpoint(root, owner, process))
            subprocess.run([str(binary), *[str(n) for entry in ready for n in entry]], check=True, timeout=60)
            for pid, port in ready:
                print(command(port, "stats"), flush=True)
        finally:
            for pid, port in ready:
                try:
                    if re.search(rf"\bpid={pid}\b", command(port, "stats")):
                        print(f"quit PID {pid}: {command(port, 'quit')}", flush=True)
                except OSError:
                    pass
            for process, log in processes:
                try:
                    print(f"isolated process {process.pid} exited {process.wait(timeout=12)}", flush=True)
                except subprocess.TimeoutExpired:
                    print(f"Isolated process {process.pid} did not exit; logs: {log.name}", flush=True)
                    # No process-name kill and no stop command on an unverified endpoint.
                finally:
                    log.close()

if __name__ == "__main__":
    main()
