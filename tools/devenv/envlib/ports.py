import json
import re
import sys
from pathlib import Path

from envlib import core, state

SLOTS = 10
PORT_BASE = 20000
GA4_MOCK = 18120
PORTS = (
    3000, 3001, 3002, 3003, 3030, 4317, 4318, 5050, 5432, 6333, 6334, 6379, 8001, 8080, 8083, 8088, 8889, 9000, 9001, 9090,
    9200, 9644, 16686, 18067, 18099, 18100, 18110, GA4_MOCK, 19092, 50059, 50060, 50067, 3004,
)


def listening_ports():
    ports = set()
    res = core.run(["lsof", "-nP", "-iTCP", "-sTCP:LISTEN"], check=False, capture=True)
    for line in res.stdout.splitlines()[1:]:
        m = re.search(r":(\d+) \(LISTEN\)", line)
        if m:
            ports.add(int(m.group(1)))
    return ports


def feature_port(p, slot):
    if p not in PORTS:
        sys.exit(f"agora-env: host port {p} has no place in PORTS of {Path(__file__).name}; add it there")
    return PORT_BASE + 100 * slot + PORTS.index(p)


def free_slot():
    taken = {json.loads(p.read_text()).get("slot") for p in state.STATE_ROOT.glob("*/state.json")}
    busy = listening_ports()
    for slot in range(SLOTS):
        if slot not in taken and not busy & {feature_port(p, slot) for p in PORTS}:
            return slot
    sys.exit(f"agora-env: no free slot, {SLOTS} envs at most; see `agora_env.py ls` and take one `down`")


def port_map(services, slot):
    pm = {}
    for s in services.values():
        for p in s.get("ports") or []:
            if p.get("published"):
                pub = int(str(p["published"]).split("-")[0])
                pm[pub] = feature_port(pub, slot)
    return pm


def rewrite_local(value, pm):
    def sub(m):
        return f"{m.group(1)}:{pm.get(int(m.group(2)), int(m.group(2)))}"
    return re.sub(r"\b(localhost|127\.0\.0\.1):(\d{2,5})\b", sub, value)
