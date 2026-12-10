// Registers a throwaway client on the demo shop and shows its card as a QR code to scan.
import QRCode from 'qrcode';

const phone = `2${String(Date.now()).slice(-7)}`;
const res = await fetch('http://localhost:8080/j/salon-el-houma', {
  method: 'POST',
  body: new URLSearchParams({ name: process.argv[2] ?? 'سامي', phone }),
});
const token = (await res.text()).match(/data-card="([^"]+)"/)?.[1];
if (!token) throw new Error(`join failed (${res.status}): is the backend running and seeded?`);
console.log(await QRCode.toString(token, { type: 'terminal', small: true }));
await QRCode.toFile('test-card.png', token, { width: 600 });
console.log('Also saved to barber-app/test-card.png');
