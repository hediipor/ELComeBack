import basicSsl from '@vitejs/plugin-basic-ssl';
import { defineConfig } from 'vite';

// Same origin as the API, so the SameSite=Strict session cookie works.
const proxy = { '/api': 'http://localhost:8080', '/j': 'http://localhost:8080', '/c': 'http://localhost:8080' };

// `--mode phone` serves HTTPS on the local network: phones only open the camera over HTTPS.
export default defineConfig(({ mode }) => ({
  plugins: mode === 'phone' ? [basicSsl()] : [],
  server: { proxy },
  preview: { proxy, host: mode === 'phone' },
}));
