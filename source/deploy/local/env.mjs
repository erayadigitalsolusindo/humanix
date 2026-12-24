// Membuat .env berisi kunci acak, sekali saja: kunci yang diganti membuat MFA dan kredensial IAS yang tersimpan tidak terbaca.
import { generateKeyPairSync, randomBytes } from 'node:crypto';
import { writeFileSync } from 'node:fs';

const key = () => randomBytes(32).toString('base64');
const { privateKey } = generateKeyPairSync('rsa', { modulusLength: 2048 });
const pem = Buffer.from(privateKey.export({ type: 'pkcs8', format: 'pem' })).toString('base64');
try {
  writeFileSync('.env', `HR_SECRET_KEY=${key()}\nIAS_SECRET_KEY=${key()}\nIAS_SSO_CLIENT_SECRET=${randomBytes(32).toString('hex')}\nOIDC_SIGNING_KEY=${pem}\n`, { flag: 'wx' });
  console.log('.env dibuat.');
} catch (e) {
  if (e.code !== 'EEXIST') throw e;
  console.log('.env sudah ada, tidak diubah.');
}
