"""aiohttp 应用：静态页、上传、配置 API、两个 WebSocket 端点。"""
import os

from aiohttp import web

from doorbell import config_store, device, display
from doorbell.server import DoorbellServer

BASE_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DATA_DIR = os.path.join(BASE_DIR, "data")
WEB_DIR = os.path.join(BASE_DIR, "web")
UPLOADS_DIR = os.path.join(DATA_DIR, "uploads")


def create_app(store, recordings_dir: str, web_root: str = WEB_DIR, uploads_dir: str = UPLOADS_DIR) -> web.Application:
    srv = DoorbellServer(store, recordings_dir)
    app = web.Application(middlewares=[demo_guard] if os.environ.get("DOORBELL_PUBLIC_DEMO") == "1" else [])
    app["server"] = srv
    app["store"] = store
    app["web_root"] = web_root
    app["uploads_dir"] = uploads_dir
    app.router.add_get("/", index)
    app.router.add_get("/app.js", js_file)
    app.router.add_get("/libopus.js", js_file)
    app.router.add_get("/assets/{name}", assets)
    app.router.add_post("/api/upload", api_upload)
    app.router.add_get("/api/config", api_config)
    app.router.add_post("/api/config", api_config)
    app.router.add_get("/xiaozhi/v1/", ws_device)
    app.router.add_get("/display", ws_display)
    return app


@web.middleware
async def demo_guard(request, handler):
    """Public demo uses local simulator only; no public uploads or real devices."""
    if request.path == "/xiaozhi/v1/" and request.remote not in ("127.0.0.1", "::1"):
        raise web.HTTPForbidden(text="Demo accepts only its local simulator")
    if request.path == "/api/upload":
        raise web.HTTPForbidden(text="Uploads are disabled in the public demo")
    return await handler(request)


async def index(request):
    return web.FileResponse(os.path.join(request.app["web_root"], "index.html"))


async def assets(request):
    name = request.match_info["name"]
    upload = os.path.join(request.app["uploads_dir"], name)
    if os.path.exists(upload):
        return web.FileResponse(upload)
    return web.FileResponse(os.path.join(request.app["web_root"], "assets", name))


async def js_file(request):
    # 两条路由共用：/app.js 与 /libopus.js，均从 web/ 目录返回。
    filename = os.path.basename(request.path)
    return web.FileResponse(os.path.join(request.app["web_root"], filename))


async def api_upload(request):
    key = request.query.get("key", "")
    if key not in ("bg", "knock"):
        return web.json_response({"ok": False, "message": "bad key"}, status=400)
    reader = await request.multipart()
    field = await reader.next()
    if field is None:
        return web.json_response({"ok": False, "message": "no file"}, status=400)
    ext = os.path.splitext(field.filename or "")[1] or ".bin"
    os.makedirs(request.app["uploads_dir"], exist_ok=True)
    dest = os.path.join(request.app["uploads_dir"], f"{key}{ext}")
    with open(dest, "wb") as f:
        while True:
            chunk = await field.read_chunk()
            if not chunk:
                break
            f.write(chunk)
    store = request.app["store"]
    # Wire key is bg|knock; the config store uses background|knock.
    asset_key = "background" if key == "bg" else key
    store.set_asset(asset_key, os.path.basename(dest))
    return web.json_response({"ok": True, "url": f"/assets/{os.path.basename(dest)}"})


async def api_config(request):
    srv = request.app["server"]
    if request.method == "GET":
        return web.json_response(srv.get_config())
    try:
        data = await request.json()
    except ValueError:
        return web.json_response({"ok": False}, status=400)
    if not isinstance(data, dict):
        return web.json_response({"ok": False}, status=400)
    dev = await srv.apply_config(data.get("work_mode"), data.get("ring_duration"))
    return web.json_response(dev)


async def ws_device(request):
    ws = web.WebSocketResponse(max_msg_size=4 * 1024 * 1024)
    await ws.prepare(request)
    server = request.app["server"]
    store = request.app["store"]
    device_id = request.headers.get("Device-Id", "")
    client_id = request.headers.get("Client-Id", "")
    conn = device.DeviceConnection(ws, device_id, client_id, server, store)
    await server.on_device_connected(conn)
    await conn.run()
    return ws


async def ws_display(request):
    ws = web.WebSocketResponse(max_msg_size=4 * 1024 * 1024)
    await ws.prepare(request)
    server = request.app["server"]
    store = request.app["store"]
    conn = display.DisplayConnection(ws, server, store)
    await conn.run()
    return ws
