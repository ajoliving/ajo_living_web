import asyncio
import pytest
import pytest_asyncio
from aiohttp import WSMsgType
from aiohttp.test_utils import TestClient, TestServer
from platform_service.app import create_app
from doorbell import protocol

SERVICE = 's' * 40
TICKET = 't' * 40
HEADERS = {'Authorization': 'Bearer ' + SERVICE}

@pytest_asyncio.fixture
async def client(tmp_path):
    app = create_app(str(tmp_path / 'db.sqlite'), str(tmp_path), SERVICE, TICKET, 'e'*40)
    async with TestClient(TestServer(app)) as c:
        yield c

async def issue(client, device, building, subject):
    return await client.post('/api/service/tickets', headers=HEADERS, json={'device_id':device, 'building_id':building, 'subject':subject})

@pytest.mark.asyncio
async def test_building_members_share_device_and_other_building_cannot_access(client):
    response = await client.post('/api/service/devices', headers=HEADERS, json={'id':'front','name':'Front','building_id':'A'})
    secret = (await response.json())['device_secret']
    assert (await client.get('/api/service/devices?building_id=A&subject=one', headers=HEADERS)).status == 200
    for subject in ('one','two'):
        result = await client.get('/api/service/devices?building_id=A&subject='+subject, headers=HEADERS)
        assert [d['id'] for d in (await result.json())['devices']] == ['front']
    assert (await issue(client,'front','B','one')).status == 403
    assert (await client.get('/api/service/devices?building_id=B&subject=one',headers=HEADERS)).status == 200
    assert (await (await client.get('/api/service/devices?building_id=B&subject=one',headers=HEADERS)).json())['devices'] == []
    assert (await client.get('/api/service/devices?building_id=A&subject=one')).status == 401
    assert (await client.post('/api/service/bind',headers=HEADERS,json={})).status == 404
    device = await client.ws_connect('/xiaozhi/v1/',headers={'Client-Id':'front','Authorization':'Bearer '+secret})
    tokens = [(await (await issue(client,'front','A',subject)).json())['ticket'] for subject in ('one','two')]
    viewers = [await client.ws_connect('/ws/devices/front?ticket='+token) for token in tokens]
    await device.send_bytes(protocol.build_binary(protocol.VIDEO,b'frame'))
    for viewer in viewers:
        while True:
            msg = await viewer.receive(timeout=2)
            if msg.type == WSMsgType.BINARY:
                assert b'frame' in msg.data; break
    await viewers[0].send_json({'type':'wake','on':True})
    await viewers[1].send_json({'type':'wake','on':True})
    while True:
        msg = await viewers[1].receive(timeout=2)
        if msg.type == WSMsgType.TEXT and msg.json().get('type') == 'call_busy': break
    for ws in viewers+[device]: await ws.close()

@pytest.mark.asyncio
async def test_rebinding_and_disable_revoke_old_tickets_and_connections(client):
    await client.post('/api/service/devices',headers=HEADERS,json={'id':'front','name':'Front','building_id':'A'})
    token=(await (await issue(client,'front','A','one')).json())['ticket']
    viewer=await client.ws_connect('/ws/devices/front?ticket='+token)
    assert (await client.patch('/api/service/admin/devices/front',headers=HEADERS,json={'building_id':'B'})).status == 200
    while True:
        msg=await viewer.receive(timeout=2)
        if msg.type in (WSMsgType.CLOSE,WSMsgType.CLOSED): break
    assert (await client.get('/viewer/front?ticket='+token)).status == 401
    await client.patch('/api/service/admin/devices/front',headers=HEADERS,json={'building_id':'A'})
    assert (await client.get('/viewer/front?ticket='+token)).status == 401
    token=(await (await issue(client,'front','A','one')).json())['ticket']
    await client.patch('/api/service/admin/devices/front',headers=HEADERS,json={'enabled':False})
    await client.patch('/api/service/admin/devices/front',headers=HEADERS,json={'enabled':True})
    assert (await client.get('/viewer/front?ticket='+token)).status == 401

@pytest.mark.asyncio
async def test_secret_is_recoverable_only_by_service_and_stored_encrypted(client):
    response = await client.post('/api/service/devices',headers=HEADERS,json={'id':'front','name':'Front','building_id':'A'})
    secret=(await response.json())['device_secret']
    assert (await client.get('/api/service/admin/devices/front/secret')).status == 401
    response=await client.get('/api/service/admin/devices/front/secret',headers=HEADERS)
    assert response.headers['Cache-Control'] == 'no-store'
    assert (await response.json()) == {'available':True,'device_secret':secret}
    row=client.app['registry'].db.execute('SELECT secret_hash,secret_ciphertext FROM devices WHERE id=?',('front',)).fetchone()
    assert secret not in row and secret not in row[1]
    data=await (await client.get('/api/service/devices?building_id=A&subject=u',headers=HEADERS)).json()
    assert secret not in str(data)
