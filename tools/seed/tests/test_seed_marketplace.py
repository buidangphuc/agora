import json
import os
import subprocess
import threading
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

SEED = Path(__file__).resolve().parents[1] / "seed-marketplace.sh"


class Platform(ThreadingHTTPServer):
    def __init__(self, limit=10, refuse_shops=False):
        super().__init__(("127.0.0.1", 0), Handler)
        self.uploads = {}
        self.submissions = {}
        self.verified = set()
        self.listings = {}
        self.shops = {}
        self.groups = []
        self.staff = []
        self.writes = []
        self.refuse_shops = refuse_shops
        self.limit = limit


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        return

    def reply(self, body, status=200):
        data = json.dumps(body, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def body(self):
        return self.rfile.read(int(self.headers.get("Content-Length", 0)))

    def do_PUT(self):
        upload = self.server.uploads.get(self.path)
        if upload:
            upload["stored"] = len(self.body())
        self.reply({}, 200 if upload else 404)

    def staff_service(self, method, request, user):
        if user != "admin":
            return self.reply({"code": "permission_denied"}, 403)
        if method == "ListStaffGroups":
            return self.reply({"groups": self.server.groups})
        if method == "ListStaff":
            shown = ("userId", "displayName", "groups")
            return self.reply({"members": [{key: m[key] for key in shown} for m in self.server.staff]})
        self.server.writes.append(method)
        if method == "CreateStaffGroup":
            group = {"id": str(uuid.uuid4()), "name": request["name"], "permissions": sorted(request["permissions"])}
            self.server.groups.append(group)
            return self.reply({"group": group})
        if method == "ResetStaffPassword":
            member = next(m for m in self.server.staff if m["userId"] == request["userId"])
            member.update(password=uuid.uuid4().hex, mustChange=True)
            return self.reply({"oneTimePassword": member["password"]})
        groups = [{"id": g["id"], "name": g["name"]} for g in self.server.groups if g["id"] in request["groupIds"]]
        member = {"userId": str(uuid.uuid4()), "identifier": request["identifier"], "displayName": request["displayName"],
                  "groups": groups, "password": uuid.uuid4().hex, "mustChange": True}
        self.server.staff.append(member)
        return self.reply({"member": {"userId": member["userId"]}, "oneTimePassword": member["password"]})

    def do_POST(self):
        request = json.loads(self.body() or b"{}")
        method = self.path.rsplit("/", 1)[-1]
        user = self.headers.get("Authorization", "").removeprefix("bearer token-")
        if method == "Login":
            member = next((m for m in self.server.staff if m["identifier"] == request["identifier"]), None)
            if member is None and request["identifier"] == "shipping@agora.test":
                return self.reply({"code": "unauthenticated"}, 401)
            if member is None:
                return self.reply({"result": {"token": f"token-{request['identifier']}"}})
            if request["password"] != member["password"]:
                return self.reply({"code": "unauthenticated"}, 401)
            return self.reply({"result": {"token": f"token-{member['userId']}", "mustChangePassword": member["mustChange"]}})
        if method in ("ListStaffGroups", "CreateStaffGroup", "ListStaff", "CreateStaff", "ResetStaffPassword"):
            return self.staff_service(method, request, user)
        if method == "ChangePassword":
            member = next(m for m in self.server.staff if m["userId"] == request["userId"])
            if user != member["userId"] or request["oldPassword"] != member["password"]:
                return self.reply({"code": "permission_denied"}, 403)
            self.server.writes.append(method)
            member.update(password=request["newPassword"], mustChange=False)
            return self.reply({"success": True})
        if method == "GetVerificationStatus":
            state = "VERIFIED" if user in self.server.verified else "NOT_SUBMITTED"
            return self.reply({"status": f"VERIFICATION_STATUS_{state}"})
        if method == "CreateKycUploadUrl":
            ref = uuid.uuid4().hex
            self.server.uploads[f"/kyc/{ref}"] = {"owner": user, "size": request["sizeBytes"]}
            return self.reply({"uploadUrl": f"http://objects.test/kyc/{ref}", "docRef": ref})
        if method == "SubmitKyc":
            upload = self.server.uploads.get(f"/kyc/{request['docRef']}", {})
            if upload.get("owner") != user or upload.get("stored") != upload.get("size"):
                return self.reply({"code": "failed_precondition"}, 400)
            submission = uuid.uuid4().hex
            self.server.submissions[submission] = user
            return self.reply({"id": submission})
        if method == "ReviewKyc":
            if user != "admin" or request.get("reviewDecision") != "KYC_DECISION_APPROVE":
                return self.reply({"code": "permission_denied"}, 403)
            self.server.verified.add(self.server.submissions[request["id"]])
        if method == "CreateShop":
            if self.server.refuse_shops:
                return self.reply({"code": "unavailable", "message": "shop is down"}, 503)
            self.server.shops[user] = request
            return self.reply({"shop": {"shopId": str(uuid.uuid4())}, "created": True})
        if method == "CreateListing":
            if sum(item["seller"] == user for item in self.server.listings.values()) >= self.server.limit:
                return self.reply({"code": "resource_exhausted", "message": "listing limit of the current plan reached"}, 429)
            listing = {"id": str(uuid.uuid4()), "status": request["listing"]["status"], "stock": request["listing"].get("stock", 0)}
            if listing["status"] == "LISTING_STATUS_PUBLISHED":
                listing["status"] = "LISTING_STATUS_PENDING_REVIEW"
            self.server.listings[listing["id"]] = listing | {"seller": user}
            return self.reply({"listing": listing})
        if method == "ModerateListing":
            if user != "admin" or request.get("decision") != "MODERATION_DECISION_APPROVE":
                return self.reply({"code": "permission_denied"}, 403)
            self.server.listings[request["listingId"]]["status"] = "LISTING_STATUS_PUBLISHED"
        return self.reply({})


def seed(platform, per_shop):
    return seed_runs(platform, per_shop, 1)[0]


def seed_runs(platform, per_shop, times):
    threading.Thread(target=platform.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{platform.server_address[1]}"
    env = {
        "PATH": os.environ["PATH"],
        "GATEWAY_URL": url,
        "KYC_S3_ENDPOINT": url,
        "PER_SHOP": str(per_shop),
        "ADMIN_EMAIL": "admin",
    }
    try:
        return [
            subprocess.run(["bash", str(SEED)], env=env, capture_output=True, text=True, timeout=120, check=False)
            for _ in range(times)
        ]
    finally:
        platform.shutdown()
        platform.server_close()


def test_marketplace_seed_leaves_the_demo_shops_verified():
    platform = Platform()
    result = seed(platform, 1)
    assert result.returncode == 0, result.stdout + result.stderr
    assert platform.verified == {"0900000131", "0900000132", "0900000133"}, result.stdout


def test_marketplace_seed_leaves_no_listing_waiting_for_review():
    platform = Platform()
    result = seed(platform, 4)
    assert result.returncode == 0, result.stdout + result.stderr
    states = [item["status"] for item in platform.listings.values()]
    assert len(states) == 12
    assert "LISTING_STATUS_PENDING_REVIEW" not in states, result.stdout
    assert all(item["stock"] > 0 for item in platform.listings.values())


def test_marketplace_seed_counts_only_the_listings_that_exist():
    platform = Platform(limit=2)
    result = seed(platform, 4)
    assert result.returncode == 0, result.stdout + result.stderr
    assert "done: 6 listings created" in result.stdout
    assert "listing limit of the current plan reached" in result.stdout


def test_marketplace_seed_opens_a_shop_for_each_demo_seller():
    platform = Platform()
    result = seed(platform, 1)
    assert result.returncode == 0, result.stdout + result.stderr
    place = {"province": "PROVINCE_HA_NOI", "wardCode": "00008"}
    assert platform.shops == {
        "0900000131": {"name": "Shop Thanh Lý", **place},
        "0900000132": {"name": "Shop Điện Máy", **place},
        "0900000133": {"name": "Shop Thời Trang", **place},
    }


def test_marketplace_seed_stops_when_a_shop_cannot_be_opened():
    platform = Platform(refuse_shops=True)
    result = seed(platform, 1)
    assert result.returncode != 0, result.stdout
    assert "shop is down" in result.stdout + result.stderr
    assert platform.listings == {}


def test_marketplace_seed_makes_one_shipping_admin_once():
    platform = Platform()
    first, second = seed_runs(platform, 1, 2)
    assert first.returncode == 0 and second.returncode == 0, first.stdout + second.stdout + second.stderr
    assert [(g["name"], g["permissions"]) for g in platform.groups] == [("Vận chuyển", ["shipment.edit", "shipment.view"])]
    (member,) = platform.staff
    assert (member["identifier"], member["displayName"], member["mustChange"]) == ("shipping@agora.test", "admin vận chuyển", False)
    assert platform.writes == ["CreateStaffGroup", "CreateStaff", "ChangePassword"], second.stdout


def test_marketplace_seed_finishes_a_shipping_admin_left_with_a_one_time_password():
    platform = Platform()
    platform.groups.append({"id": "g1", "name": "Vận chuyển", "permissions": ["shipment.edit", "shipment.view"]})
    platform.staff.append({"userId": "u1", "identifier": "shipping@agora.test", "displayName": "admin vận chuyển",
                           "groups": [{"id": "g1", "name": "Vận chuyển"}], "password": "lost", "mustChange": True})
    result = seed(platform, 1)
    assert result.returncode == 0, result.stdout + result.stderr
    assert platform.writes == ["ResetStaffPassword", "ChangePassword"], result.stdout
    assert platform.staff[0]["mustChange"] is False
