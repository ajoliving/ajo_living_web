"""Run behind an HTTPS/WSS reverse proxy; internal API requires a service credential."""
import os
from aiohttp import web
from platform_service.app import create_app

data = os.environ.get('DOORBELL_DATA_DIR', 'platform-data')
os.makedirs(data, exist_ok=True)
app = create_app(os.path.join(data, 'devices.sqlite3'), data, os.environ['DOORBELL_SERVICE_KEY'], os.environ['DOORBELL_TICKET_KEY'], os.environ['DOORBELL_ENCRYPTION_KEY'])
web.run_app(app, host=os.environ.get('DOORBELL_HOST', '127.0.0.1'), port=int(os.environ.get('DOORBELL_PORT', '20052')))
