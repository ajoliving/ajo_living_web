"""Authenticated, single-process device gateway using the handover WebSocket protocol."""
import asyncio
import base64
import hashlib
import hmac
import json
import os
import re
import secrets
import sqlite3
import time

from aiohttp import web
from cryptography.hazmat.primitives.ciphers.aead import AESGCM

from doorbell import device, display, protocol
from doorbell.config_store import ConfigStore
from doorbell.server import DoorbellServer


def digest(secret):
    return hashlib.sha256(secret.encode()).hexdigest()


class Registry:
    def __init__(self, path, encryption_key):
        self.cipher = AESGCM(hashlib.sha256(encryption_key.encode()).digest())
        self.db = sqlite3.connect(path)
        self.db.execute("PRAGMA foreign_keys=ON")
        self.db.execute("""CREATE TABLE IF NOT EXISTS devices (
            id TEXT PRIMARY KEY, name TEXT NOT NULL, building_id TEXT NOT NULL,
            unit_id TEXT NOT NULL DEFAULT '', secret_hash TEXT NOT NULL,
            pairing_hash TEXT NOT NULL, pairing_expires INTEGER NOT NULL,
            enabled INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL
        )""")
        columns = {row[1] for row in self.db.execute("PRAGMA table_info(devices)")}
        if 'access_version' not in columns:
            self.db.execute("ALTER TABLE devices ADD COLUMN access_version INTEGER NOT NULL DEFAULT 0")
        if 'secret_ciphertext' not in columns:
            self.db.execute("ALTER TABLE devices ADD COLUMN secret_ciphertext TEXT")
        self.db.execute("""CREATE TABLE IF NOT EXISTS grants (
            device_id TEXT NOT NULL REFERENCES devices(id), subject TEXT NOT NULL,
            PRIMARY KEY(device_id,subject)
        )""")
        self.db.commit()

    def get(self, identifier):
        row = self.db.execute("SELECT id,name,building_id,unit_id,secret_hash,pairing_hash,pairing_expires,enabled,access_version FROM devices WHERE id=?", (identifier,)).fetchone()
        return dict(zip(('id','name','building_id','unit_id','secret_hash','pairing_hash','pairing_expires','enabled','access_version'), row)) if row else None

    def add(self, identifier, name, building, unit):
        secret = secrets.token_urlsafe(32)
        pairing_code = secrets.token_urlsafe(24)
        now = int(time.time())
        nonce = os.urandom(12)
        ciphertext = base64.urlsafe_b64encode(nonce + self.cipher.encrypt(nonce, secret.encode(), identifier.encode())).decode()
        self.db.execute("INSERT INTO devices (id,name,building_id,unit_id,secret_hash,pairing_hash,pairing_expires,enabled,created_at,secret_ciphertext) VALUES (?,?,?,?,?,?,?,1,?,?)", (identifier, name, building, unit, digest(secret), digest(pairing_code), now + 86400, now, ciphertext))
        self.db.commit()
        return secret, pairing_code

    def recover_secret(self, identifier):
        row = self.db.execute("SELECT secret_ciphertext FROM devices WHERE id=?", (identifier,)).fetchone()
        if not row or not row[0]:
            return None
        value = base64.urlsafe_b64decode(row[0])
        return self.cipher.decrypt(value[:12], value[12:], identifier.encode()).decode()

    def save_existing_secret(self, identifier, secret):
        row = self.get(identifier)
        if not row or not hmac.compare_digest(row['secret_hash'], digest(secret)):
            raise ValueError('device secret does not match')
        nonce = os.urandom(12)
        value = base64.urlsafe_b64encode(nonce + self.cipher.encrypt(nonce, secret.encode(), identifier.encode())).decode()
        self.db.execute("UPDATE devices SET secret_ciphertext=? WHERE id=?", (value, identifier))
        self.db.commit()

    def list(self, building, subject=None):
        if subject is None:
            ids = self.db.execute("SELECT id FROM devices WHERE building_id=? AND enabled=1 ORDER BY name,id", (building,)).fetchall()
        else:
            ids = self.db.execute("SELECT d.id FROM devices d JOIN grants g ON d.id=g.device_id WHERE d.building_id=? AND d.enabled=1 AND g.subject=? ORDER BY d.name,d.id", (building, subject)).fetchall()
        return [self.get(row[0]) for row in ids]

    def authorized(self, identifier, subject):
        return bool(self.db.execute("SELECT 1 FROM grants WHERE device_id=? AND subject=?", (identifier, subject)).fetchone())

    def claim(self, identifier, subject):
        self.db.execute("INSERT INTO grants(device_id,subject) VALUES (?,?)", (identifier, subject))
        self.db.execute("UPDATE devices SET pairing_hash='', pairing_expires=0 WHERE id=?", (identifier,))
        self.db.commit()


class ViewerConnection(display.DisplayConnection):
    async def _handle_text(self, text):
        try:
            message = json.loads(text)
        except (ValueError, TypeError):
            return
        if not isinstance(message, dict) or message.get('type') not in ('wake', 'list_recordings'):
            return
        await super()._handle_text(text)


class Room(DoorbellServer):
    def __init__(self, store, recordings_dir):
        super().__init__(store, recordings_dir)
        self.answerer = None
        self.connection_lock = asyncio.Lock()

    async def on_device_streaming_changed(self, conn):
        # Recording is intentionally disabled until retention and access controls exist.
        await self.broadcast_device()

    async def on_display_wake(self, conn, on):
        if on:
            if self.answerer is not None and self.answerer is not conn:
                await conn.send_json({'type': 'call_busy'})
                return
            if self.device is None:
                await conn.send_json({'type': 'device_offline'})
                return
            self.answerer = conn
        elif self.answerer is not conn:
            return
        else:
            self.answerer = None
        await super().on_display_wake(conn, on)
        await self._send_to_all_displays(lambda d: d.send_json({'type': 'call_state', 'busy': self.answerer is not None, 'mine': d is self.answerer}))

    async def relay_device_audio(self, conn, payload):
        if self.answerer is not None:
            frame = protocol.build_display_frame(protocol.TAG_AUDIO, payload)
            await self._send_to_display(self.answerer, self.answerer.send_bytes(frame))

    async def relay_display_audio(self, conn, payload):
        if self.answerer is conn:
            await super().relay_display_audio(conn, payload)

    async def on_display_disconnected(self, conn):
        if self.answerer is conn:
            await self.on_display_wake(conn, False)
        await super().on_display_disconnected(conn)

    async def on_device_disconnected(self, conn):
        if self.device is conn:
            self.answerer = None
        await super().on_device_disconnected(conn)


def sign_ticket(key, identifier, subject, building, version, ttl=120):
    payload = json.dumps({'device': identifier, 'sub': subject, 'building': building, 'version': version, 'exp': int(time.time()) + ttl}, separators=(',', ':')).encode()
    encoded = base64.urlsafe_b64encode(payload).rstrip(b'=').decode()
    signature = base64.urlsafe_b64encode(hmac.new(key.encode(), encoded.encode(), hashlib.sha256).digest()).rstrip(b'=').decode()
    return encoded + '.' + signature


def verify_ticket(key, token, identifier):
    try:
        encoded, signature = token.split('.')
        expected = base64.urlsafe_b64encode(hmac.new(key.encode(), encoded.encode(), hashlib.sha256).digest()).rstrip(b'=').decode()
        if not hmac.compare_digest(signature, expected):
            return False
        data = json.loads(base64.urlsafe_b64decode(encoded + '=' * (-len(encoded) % 4)))
        return data['device'] == identifier and isinstance(data['exp'], int) and data['exp'] > int(time.time()) and bool(data['sub'])
    except (ValueError, KeyError, TypeError, json.JSONDecodeError):
        return False


def create_app(db_path, data_dir, service_key, ticket_key, encryption_key):
    if len(service_key) < 32 or len(ticket_key) < 32 or len(encryption_key) < 32:
        raise ValueError('service, ticket and encryption keys must each contain at least 32 characters')
    os.makedirs(data_dir, exist_ok=True)
    registry = Registry(db_path, encryption_key)
    config = ConfigStore(os.path.join(data_dir, 'config.json'))
    rooms = {}
    app = web.Application(client_max_size=64 * 1024)
    app['registry'] = registry
    app['rooms'] = rooms
    app['config'] = config

    def room(identifier):
        if identifier not in rooms:
            rooms[identifier] = Room(config, os.path.join(data_dir, 'recordings'))
        return rooms[identifier]

    def authorized_ticket(token, identifier):
        if not verify_ticket(ticket_key, token, identifier):
            return False
        try:
            encoded = token.split('.')[0]
            claims = json.loads(base64.urlsafe_b64decode(encoded + '=' * (-len(encoded) % 4)))
            record = registry.get(identifier)
            return bool(record and record['enabled'] and record['building_id'] == claims.get('building') and record['access_version'] == claims.get('version'))
        except (ValueError, KeyError, TypeError, json.JSONDecodeError):
            return False

    def authenticated(request):
        value = request.headers.get('Authorization', '')
        if not hmac.compare_digest(value, 'Bearer ' + service_key):
            raise web.HTTPUnauthorized()

    async def body(request):
        try:
            value = await request.json()
            if not isinstance(value, dict):
                raise ValueError()
            return value
        except (ValueError, json.JSONDecodeError):
            raise web.HTTPBadRequest(text='JSON object required')

    def public_device(record):
        return {k: record[k] for k in ('id', 'name', 'building_id', 'unit_id')} | {'enabled': bool(record['enabled']), 'online': bool(rooms.get(record['id']) and rooms[record['id']].device)} | config.get_device(record['id'])

    async def health(request):
        return web.json_response({'ok': True})

    async def add(request):
        authenticated(request)
        data = await body(request)
        fields = [str(data.get(k, '')).strip() for k in ('id', 'name', 'building_id', 'unit_id')]
        identifier, name, building, unit = fields
        if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9._:-]{0,127}', identifier) or not name or not building or any(len(x) > 128 for x in fields):
            raise web.HTTPBadRequest(text='invalid device fields')
        try:
            secret, pairing_code = registry.add(identifier, name, building, unit)
        except sqlite3.IntegrityError:
            raise web.HTTPConflict(text='device already exists')
        return web.json_response({'device': public_device(registry.get(identifier)), 'device_secret': secret}, status=201)

    async def admin_secret(request):
        authenticated(request)
        identifier = request.match_info['id']
        if not registry.get(identifier):
            raise web.HTTPNotFound()
        secret = registry.recover_secret(identifier)
        response = web.json_response({'device_secret': secret, 'available': secret is not None})
        response.headers['Cache-Control'] = 'no-store'
        return response

    async def admin_list(request):
        authenticated(request)
        ids = registry.db.execute('SELECT id FROM devices ORDER BY name,id').fetchall()
        return web.json_response({'devices': [public_device(registry.get(row[0])) for row in ids]})

    async def update_device(request):
        authenticated(request)
        identifier = request.match_info['id']
        record = registry.get(identifier)
        if not record:
            raise web.HTTPNotFound()
        data = await body(request)
        name = str(data.get('name', record['name'])).strip()
        building = str(data.get('building_id', record['building_id'])).strip()
        unit = str(data.get('unit_id', record['unit_id'])).strip()
        enabled = data.get('enabled', bool(record['enabled']))
        work_mode = data.get('work_mode', config.get_device(identifier)['work_mode'])
        duration = data.get('ring_duration', config.get_device(identifier)['ring_duration'])
        if type(work_mode) is not int or work_mode not in (0, 1) or type(duration) is not int or not 5 <= duration <= 120:
            raise web.HTTPBadRequest(text='invalid device configuration')
        if not name or not building or any(len(x) > 128 for x in (name, building, unit)) or not isinstance(enabled, bool):
            raise web.HTTPBadRequest(text='invalid device fields')
        if building != record['building_id'] or unit != record['unit_id']:
            registry.db.execute('UPDATE devices SET access_version=access_version+1 WHERE id=?', (identifier,))
            registry.db.execute('DELETE FROM grants WHERE device_id=?', (identifier,))
            registry.db.execute("UPDATE devices SET pairing_hash='', pairing_expires=0 WHERE id=?", (identifier,))
        if not enabled and record['enabled']:
            registry.db.execute('UPDATE devices SET access_version=access_version+1 WHERE id=?', (identifier,))
        registry.db.execute('UPDATE devices SET name=?,building_id=?,unit_id=?,enabled=? WHERE id=?', (name, building, unit, enabled, identifier))
        registry.db.commit()
        settings = config.update_device(identifier, work_mode, duration)
        if identifier in rooms and rooms[identifier].device and enabled:
            await rooms[identifier].device.send_config(settings['work_mode'], settings['ring_duration'])
        if identifier in rooms and (not enabled or building != record['building_id'] or unit != record['unit_id']):
            target = rooms[identifier]
            for viewer in list(target.displays):
                await viewer.ws.close(code=1008, message=b'Access changed')
            if not enabled and target.device:
                await target.device.ws.close(code=1008, message=b'Device disabled')
        return web.json_response({'device': public_device(registry.get(identifier))})

    async def admin_grants(request):
        authenticated(request)
        identifier = request.match_info['id']
        record = registry.get(identifier)
        if not record:
            raise web.HTTPNotFound()
        if request.method == 'GET':
            rows = registry.db.execute('SELECT subject FROM grants WHERE device_id=? ORDER BY subject', (identifier,)).fetchall()
            return web.json_response({'subjects': [row[0] for row in rows], 'building_id': record['building_id']})
        data = await body(request)
        subject = str(data.get('subject', '')).strip()
        building = str(data.get('building_id', '')).strip()
        if not subject or len(subject) > 128 or building != record['building_id'] or not record['enabled']:
            raise web.HTTPForbidden(text='device access denied')
        if request.method == 'POST':
            registry.db.execute('INSERT OR IGNORE INTO grants(device_id,subject) VALUES (?,?)', (identifier, subject))
        else:
            registry.db.execute('DELETE FROM grants WHERE device_id=? AND subject=?', (identifier, subject))
        registry.db.commit()
        if request.method == 'DELETE' and identifier in rooms:
            for viewer in list(rooms[identifier].displays):
                if getattr(viewer, 'subject', None) == subject:
                    await viewer.ws.close(code=1008, message=b'Access revoked')
        return web.json_response({'ok': True})

    async def reset_pairing(request):
        authenticated(request)
        identifier = request.match_info['id']
        record = registry.get(identifier)
        if not record or not record['enabled']:
            raise web.HTTPNotFound()
        if registry.db.execute('SELECT 1 FROM grants WHERE device_id=?', (identifier,)).fetchone():
            raise web.HTTPConflict(text='device already claimed')
        code = secrets.token_urlsafe(24)
        registry.db.execute('UPDATE devices SET pairing_hash=?,pairing_expires=? WHERE id=?', (digest(code), int(time.time()) + 86400, identifier))
        registry.db.commit()
        return web.json_response({'pairing_code': code, 'pairing_expires_in': 86400})

    async def listing(request):
        authenticated(request)
        building = request.query.get('building_id', '').strip()
        if not building or building == 'UNASSIGNED':
            raise web.HTTPBadRequest(text='building_id required')
        subject = request.query.get('subject', '').strip()
        if not subject:
            raise web.HTTPBadRequest(text='subject required')
        return web.json_response({'devices': [public_device(x) for x in registry.list(building)]})

    async def claim(request):
        authenticated(request)
        data = await body(request)
        identifier, subject = str(data.get('device_id', '')), str(data.get('subject', '')).strip()
        building, secret = str(data.get('building_id', '')).strip(), str(data.get('pairing_code', ''))
        record = registry.get(identifier)
        if not subject or len(subject) > 128:
            raise web.HTTPBadRequest(text='subject required')
        if not record or not record['enabled'] or record['building_id'] != building or not secret or record['pairing_expires'] <= int(time.time()) or not hmac.compare_digest(record['pairing_hash'], digest(secret)):
            raise web.HTTPForbidden(text='device claim failed')
        registry.claim(identifier, subject)
        return web.json_response({'device': public_device(record)})

    async def unbind(request):
        authenticated(request)
        data = await body(request)
        identifier = str(data.get('device_id', ''))
        subject = str(data.get('subject', '')).strip()
        building = str(data.get('building_id', '')).strip()
        record = registry.get(identifier)
        if not record or record['building_id'] != building or not registry.authorized(identifier, subject):
            raise web.HTTPForbidden(text='device access denied')
        registry.db.execute('DELETE FROM grants WHERE device_id=? AND subject=?', (identifier, subject))
        registry.db.commit()
        if identifier in rooms:
            for viewer in list(rooms[identifier].displays):
                if getattr(viewer, 'subject', None) == subject:
                    await viewer.ws.close(code=1008, message=b'Access revoked')
        return web.json_response({'ok': True})

    async def ticket(request):
        authenticated(request)
        data = await body(request)
        identifier, subject = str(data.get('device_id', '')), str(data.get('subject', '')).strip()
        record = registry.get(identifier)
        if not record or not record['enabled']:
            raise web.HTTPNotFound()
        if not subject or len(subject) > 128:
            raise web.HTTPBadRequest(text='subject required')
        building = str(data.get('building_id', '')).strip()
        if not building or record['building_id'] != building or building == 'UNASSIGNED':
            raise web.HTTPForbidden()
        return web.json_response({'ticket': sign_ticket(ticket_key, identifier, subject, building, record['access_version']), 'expires_in': 120})

    async def device_ws(request):
        identifier = request.headers.get('Client-Id', '')
        record = registry.get(identifier)
        auth = request.headers.get('Authorization', '')
        supplied = auth[7:] if auth.startswith('Bearer ') else ''
        if not record or not record['enabled'] or not supplied or not hmac.compare_digest(record['secret_hash'], digest(supplied)):
            raise web.HTTPUnauthorized()
        target = room(identifier)
        async with target.connection_lock:
            if target.device is not None:
                raise web.HTTPConflict(text='device already connected')
            ws = web.WebSocketResponse(max_msg_size=4 * 1024 * 1024, heartbeat=30)
            await ws.prepare(request)
            conn = device.DeviceConnection(ws, request.headers.get('Device-Id', ''), identifier, target, config)
            await target.on_device_connected(conn)
        await conn.run()
        return ws

    async def display_ws(request):
        identifier = request.match_info['id']
        record = registry.get(identifier)
        if not record or not record['enabled'] or not authorized_ticket(request.query.get('ticket', ''), identifier):
            raise web.HTTPUnauthorized()
        ws = web.WebSocketResponse(max_msg_size=4 * 1024 * 1024, heartbeat=30)
        await ws.prepare(request)
        conn = ViewerConnection(ws, room(identifier), config)
        encoded = request.query['ticket'].split('.')[0]
        conn.subject = json.loads(base64.urlsafe_b64decode(encoded + '=' * (-len(encoded) % 4)))['sub']
        await conn.run()
        return ws

    async def viewer(request):
        identifier = request.match_info['id']
        record = registry.get(identifier)
        if not record or not record['enabled'] or not authorized_ticket(request.query.get('ticket', ''), identifier):
            raise web.HTTPUnauthorized()
        response = web.FileResponse(os.path.join(os.path.dirname(__file__), 'viewer', 'index.html'))
        response.headers['Cache-Control'] = 'no-store'
        response.headers['Referrer-Policy'] = 'no-referrer'
        return response

    async def viewer_asset(request):
        paths = {'viewer-app.js': ('platform_service', 'viewer', 'app.js'), 'libopus.js': ('web', 'libopus.js'), 'bkg.png': ('web', 'assets', 'bkg.png'), 'knock.wav': ('web', 'assets', 'knock.wav')}
        name = request.match_info.get('name') or request.path.rsplit('/', 1)[-1]
        if name not in paths:
            raise web.HTTPNotFound()
        root = os.path.dirname(os.path.dirname(__file__))
        return web.FileResponse(os.path.join(root, *paths[name]))

    async def cleanup(app):
        registry.db.close()

    app.router.add_get('/health', health)
    app.router.add_get('/viewer/{id}', viewer)
    app.router.add_get('/viewer-app.js', viewer_asset)
    app.router.add_get('/libopus.js', viewer_asset)
    app.router.add_get('/assets/{name}', viewer_asset)
    app.router.add_post('/api/service/devices', add)
    app.router.add_get('/api/service/admin/devices', admin_list)
    app.router.add_get('/api/service/admin/devices/{id}/secret', admin_secret)
    app.router.add_patch('/api/service/admin/devices/{id}', update_device)
    app.router.add_get('/api/service/devices', listing)
    app.router.add_post('/api/service/tickets', ticket)
    app.router.add_get('/xiaozhi/v1/', device_ws)
    app.router.add_get('/ws/devices/{id}', display_ws)
    app.on_cleanup.append(cleanup)
    return app
