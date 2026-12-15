"""Exercise the running Docker application against its real MySQL and Fabric services.

Each run creates uniquely named demo users and products and preserves previous data.
Usage: python application/tests/core_business.py --url http://localhost:19090
"""
import argparse
import base64
import json
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default="http://localhost:19090")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    base = args.url.rstrip("/")
    stamp = time.strftime("%m%d_%H%M%S")
    password = "TraceTest2026!"
    users = {}
    results = []

    def check(name, condition, details=None):
        if not condition:
            raise AssertionError(f"{name}: {details}")
        results.append(name)
        print("PASS", name, flush=True)

    def request(path, data=None, token=None, files=(), method=None):
        headers = {}
        body = None
        if token:
            headers["Authorization"] = token
        if files:
            boundary = "FabricTraceTest" + stamp
            parts = []
            for key, value in (data or {}).items():
                parts.append((f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n').encode())
            for name, content in files:
                parts.append((f'--{boundary}\r\nContent-Disposition: form-data; name="files"; filename="{name}"\r\nContent-Type: image/png\r\n\r\n').encode() + content + b"\r\n")
            body = b"".join(parts) + f"--{boundary}--\r\n".encode()
            headers["Content-Type"] = "multipart/form-data; boundary=" + boundary
        elif data is not None:
            body = urlencode(data).encode()
            headers["Content-Type"] = "application/x-www-form-urlencoded"
        req = Request(base + path, body, headers, method=method or ("POST" if body is not None else "GET"))
        try:
            with urlopen(req, timeout=120) as response:
                payload = response.read()
                return json.loads(payload) if "json" in response.headers.get("Content-Type", "") else payload
        except HTTPError as error:
            raise AssertionError(f"HTTP {error.code} {path}: {error.read().decode(errors='replace')}") from error

    def invoke(role, code="", values=(), files=()):
        data = {"traceability_code": code}
        data.update({f"arg{i}": value for i, value in enumerate(values, 1)})
        return request("/uplink", data, users[role]["token"], files)

    def fruit(code):
        result = request("/getFruitInfo", {"traceability_code": code})
        check("anonymous product query", result.get("code") == 200, result)
        return json.loads(result["data"])

    check("HTTP health", request("/ping")["message"] == "pong")
    info = request("/blockchain/info")
    check("real blockchain info", info.get("code") == 200 and info["data"]["height"] > 0, info)

    roles = {
        "farmer": "种植户", "quality": "原材料质检机构", "factory": "工厂",
        "logistics": "物流", "shop": "商店", "consumer": "消费者"
    }
    for key, role in roles.items():
        username = "docker_" + key + "_" + stamp
        result = request("/register", {"username": username, "password": password, "userType": role})
        check("register " + role, result.get("code") == 200 and len(result.get("txid", "")) == 64, result)
        result = request("/login", {"username": username, "password": password})
        check("login " + role, result.get("code") == 200 and bool(result.get("jwt")), result)
        users[key] = {"username": username, "password": password, "token": result["jwt"], "role": role}
        info = request("/getInfo", {}, "Bearer " + result["jwt"])
        check("identity " + role, info.get("username") == username and info.get("userType") == role, info)

    invalid = request("/getFruitList", {})
    check("anonymous protected request rejected", invalid.get("code") == 401, invalid)
    invalid = request("/login", {"username": users["farmer"]["username"], "password": "wrong-password"})
    check("wrong password rejected", invalid.get("code") != 200, invalid)

    image = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aZxkAAAAASUVORK5CYII=")
    result = invoke("farmer", values=["Docker联调苹果", "陕西", "2026-03-01", "2026-11-01", "测试种植户"], files=[("first.png", image), ("second.png", image)])
    check("farmer creates product", result.get("code") == 200, result)
    code = result["traceability_code"]
    check("18-digit trace code", len(code) == 18 and code.isdigit(), code)
    transactions = [result["txid"]]
    record = fruit(code)
    filenames = record["farmer_input"]["fa_img"].split(",")
    check("two image references", len(filenames) == 2 and all(name.startswith(transactions[0]) for name in filenames), filenames)
    for name in filenames:
        check("uploaded image readable", request("/getImg/" + name) == image, name)

    premature = invoke("factory", code, ["苹果汁", "B001", "2026-11-02", "测试工厂", "10086"])
    check("factory blocked before inspection", premature.get("code") != 200, premature)
    premature = invoke("shop", code, ["2026-11-03", "2026-11-04", "测试商店", "西安", "10086"])
    check("shop blocked before logistics", premature.get("code") != 200, premature)

    stages = [
        ("quality", ["QA-" + stamp, "合格", "测试质检员", "测试质检机构", "", ""]),
        ("factory", ["苹果汁", "B-" + stamp, "2026-11-02", "测试工厂", "10086"]),
        ("logistics", ["测试司机", "13800000000", "陕A12345", "2026-11-02 08:00", "2026-11-03 08:00", "工厂到商店", "4"]),
        ("shop", ["2026-11-03", "2026-11-04", "测试商店", "西安", "10086"])
    ]
    for role, values in stages:
        result = invoke(role, code, values)
        check("record " + roles[role], result.get("code") == 200, result)
        transactions.append(result["txid"])

    record = fruit(code)
    fields = [("farmer_input", "fa_txid"), ("quality_input", "qa_txid"), ("factory_input", "fac_txid"), ("logistics_input", "txid"), ("shop_input", "sh_txid")]
    check("full five-stage trace", all(record[group][field] == tx for (group, field), tx in zip(fields, transactions)), record)
    own = request("/getFruitList", {}, users["farmer"]["token"])
    own_products = json.loads(own["data"]) if own.get("code") == 200 else []
    check("own product list", any(item["traceability_code"] == code for item in own_products), own)
    history = request("/getFruitHistory", {"traceability_code": code}, users["farmer"]["token"])
    check("five committed history records", history.get("code") == 200 and len(json.loads(history["data"])) == 5, history)
    all_products = request("/getAllFruitInfo", {}, users["consumer"]["token"])
    check("product list query", all_products.get("code") == 200 and any(item["traceability_code"] == code for item in json.loads(all_products["data"])), all_products)
    rejected = invoke("consumer", code, ["unauthorized"])
    check("consumer write rejected", rejected.get("code") != 200, rejected)

    # A failed inspection must prevent processing, even when the inspection stage exists.
    second = invoke("farmer", values=["Docker不合格样品", "陕西", "2026-03-01", "2026-11-01", "测试种植户"])
    check("create rejected-inspection sample", second.get("code") == 200, second)
    negative_code = second["traceability_code"]
    negative = invoke("quality", negative_code, ["FAIL-" + stamp, "不合格", "测试质检员", "测试质检机构", "", ""])
    check("record failed inspection", negative.get("code") == 200, negative)
    negative = invoke("factory", negative_code, ["苹果汁", "FAIL", "2026-11-02", "测试工厂", "10086"])
    check("failed inspection blocks processing", negative.get("code") != 200, negative)

    tx = request("/blockchain/transaction?" + urlencode({"txId": transactions[-1]}))
    check("real transaction lookup", tx.get("code") == 200 and tx["data"]["txId"] == transactions[-1], tx)
    blocks = request("/blockchain/blocks/recent?limit=5")
    check("recent blocks lookup", blocks.get("code") == 200 and bool(blocks["data"]), blocks)
    logout = request("/logout", {}, users["farmer"]["token"])
    check("logout response", logout.get("code") == 200, logout)
    output = {"baseUrl": base, "traceCode": code, "negativeTraceCode": negative_code, "transactions": transactions, "users": users, "passed": results}
    if args.output:
        args.output.write_text(json.dumps(output, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps({"passed": len(results), "traceCode": code, "negativeTraceCode": negative_code}, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    main()
