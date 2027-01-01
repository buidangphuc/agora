import json
import os
import sys
import urllib.error
import urllib.request

gateway, owner = os.environ["GW"], os.environ["OWNER_TOKEN"]
identifier, password = os.environ["SHIPPING_EMAIL"], os.environ["SHIPPING_PASSWORD"]
group_name, display_name = "Vận chuyển", "admin vận chuyển"


def call(method, body, token="", service="StaffService"):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    request = urllib.request.Request(f"{gateway}/platform.identity.v1.{service}/{method}", json.dumps(body).encode(), headers)
    with urllib.request.urlopen(request, timeout=30) as answer:
        return json.load(answer)


def sign_in(secret):
    return call("Login", {"identifier": identifier, "password": secret}, service="AuthService")["result"]


def members():
    cursor = ""
    while True:
        answer = call("ListStaff", {"page": {"cursor": cursor, "pageSize": 100}}, owner)
        yield from answer.get("members", [])
        cursor = answer.get("page", {}).get("nextCursor", "")
        if not cursor:
            return


try:
    try:
        if not sign_in(password).get("mustChangePassword"):
            sys.exit(0)
    except urllib.error.HTTPError as refused:
        if refused.code not in (401, 403):
            raise
    groups = call("ListStaffGroups", {}, owner).get("groups", [])
    group = next((g for g in groups if g["name"] == group_name), None)
    if group is None:
        permissions = ["shipment.view", "shipment.edit"]
        group = call("CreateStaffGroup", {"name": group_name, "permissions": permissions}, owner)["group"]
    member = next(
        (m for m in members() if m.get("displayName") == display_name and any(g["id"] == group["id"] for g in m.get("groups", []))),
        None,
    )
    if member is None:
        created = call("CreateStaff", {"identifier": identifier, "displayName": display_name, "groupIds": [group["id"]]}, owner)
        member, one_time = created["member"], created["oneTimePassword"]
    else:
        one_time = call("ResetStaffPassword", {"userId": member["userId"]}, owner)["oneTimePassword"]
    token = sign_in(one_time)["token"]
    call("ChangePassword", {"userId": member["userId"], "oldPassword": one_time, "newPassword": password}, token, "AuthService")
    print("seeded the shipping admin")
except urllib.error.HTTPError as refused:
    sys.exit(f"! could not seed the shipping admin: HTTP {refused.code} {refused.read().decode()[:200]}")
