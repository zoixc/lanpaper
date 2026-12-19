// SPDX-License-Identifier: MIT
'use strict';

const { test, expect } = require('@playwright/test');
const crypto = require('crypto');

const USER = 'e2e-admin';
const PASS = 'e2e-test-password-123';

// RFC 4226/6238 in twenty lines: the enrolment screen prints the base32
// secret, so the test can mint the same codes the server checks — no
// backdoor, no time-based guessing.
function base32Decode(text) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = 0;
  let value = 0;
  const out = [];
  for (const ch of text.toUpperCase().replace(/=+$/, '')) {
    const idx = alphabet.indexOf(ch);
    if (idx === -1) throw new Error(`bad base32 character: ${ch}`);
    value = (value << 5) | idx;
    bits += 5;
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(out);
}

function totpCode(secret, offsetSteps = 0) {
  const counter = Math.floor(Date.now() / 1000 / 30) + offsetSteps;
  const buf = Buffer.alloc(8);
  buf.writeBigUInt64BE(BigInt(counter));
  const digest = crypto.createHmac('sha1', base32Decode(secret)).update(buf).digest();
  const offset = digest[digest.length - 1] & 0x0f;
  const binary =
    ((digest[offset] & 0x7f) << 24) |
    (digest[offset + 1] << 16) |
    (digest[offset + 2] << 8) |
    digest[offset + 3];
  return String(binary % 1000000).padStart(6, '0');
}

async function fillCredentials(page) {
  await page.fill('input[name=username]', USER);
  await page.fill('input[name=password]', PASS);
}

// Secret of the enrolment this run performed, when the factor is still on.
// The safety net below uses it to put the shared server back into the state
// the other spec files expect.
let activeSecret = null;

test('two-factor enrolment gates the sign-in form', async ({ page }) => {
  test.setTimeout(90000);

  // Precondition: the factor is off, so the password alone opens the panel.
  await page.goto('/admin');
  await fillCredentials(page);
  await page.click('#loginSubmit');
  await expect(page.locator('#library')).toBeVisible();

  // Enrol: the settings sheet reads the state, the toggle returns a secret.
  await page.click('#settingsBtn');
  await expect(page.locator('#totpToggleBtn')).toBeVisible();
  await page.click('#totpToggleBtn');
  await expect(page.locator('#totpEnroll')).toBeVisible();
  const secret = await page.inputValue('#totpSecret');
  expect(secret).toMatch(/^[A-Z2-7]{32}$/);

  // The correct code activates the factor. (A wrong code here is covered by
  // the Go tests; every wrong code costs a unit of the shared brute-force
  // budget, and the suite runs three times against one server.)
  await page.fill('#totpCode', totpCode(secret));
  await page.click('#totpConfirmBtn');
  await expect(page.locator('#totpEnroll')).toBeHidden();
  activeSecret = secret;

  await page.click('#signOutBtn');
  await expect(page.locator('#loginForm')).toBeVisible();

  // Password alone no longer signs in: the form reveals the code field.
  await fillCredentials(page);
  await page.click('#loginSubmit');
  await expect(page.locator('#totpField')).toBeVisible();
  await expect(page.locator('#library')).toBeHidden();

  // A wrong code stays on the form with an error.
  await page.fill('input[name=totp]', totpCode(secret, 10));
  await page.click('#loginSubmit');
  await expect(page.locator('#loginError')).toBeVisible();
  await expect(page.locator('#library')).toBeHidden();

  // The current code opens the panel.
  await fillCredentials(page);
  await page.fill('input[name=totp]', totpCode(secret));
  await page.click('#loginSubmit');
  await expect(page.locator('#library')).toBeVisible();

  // Disabling needs a current code as well, and the secret row stays hidden:
  // this is the disable mode, not a second enrolment.
  await page.click('#settingsBtn');
  await expect(page.locator('#totpToggleBtn')).toBeVisible();
  await page.click('#totpToggleBtn');
  await expect(page.locator('#totpEnroll')).toBeVisible();
  await expect(page.locator('#totpSecretRow')).toBeHidden();
  await page.fill('#totpCode', totpCode(secret));
  await page.click('#totpConfirmBtn');
  await expect(page.locator('#totpEnroll')).toBeHidden();
  activeSecret = null;

  // The password alone works again.
  await page.click('#signOutBtn');
  await expect(page.locator('#loginForm')).toBeVisible();
  await fillCredentials(page);
  await page.click('#loginSubmit');
  await expect(page.locator('#library')).toBeVisible();
});

// The factor lives on the shared server: if a run dies while it is on, every
// later spec file (and the next browser project) would fail its plain
// sign-in. Put the server back whenever a run leaves the factor active.
test.afterEach(async ({ page }) => {
  if (!activeSecret) return;
  const secret = activeSecret;
  try {
    await page.goto('/admin');
    if (await page.locator('#loginForm').isVisible()) {
      await fillCredentials(page);
      await page.click('#loginSubmit');
      await expect(page.locator('#totpField')).toBeVisible({ timeout: 10000 });
      await page.fill('input[name=totp]', totpCode(secret));
      await page.click('#loginSubmit');
      await expect(page.locator('#library')).toBeVisible({ timeout: 10000 });
    }
    await page.click('#settingsBtn');
    await expect(page.locator('#totpToggleBtn')).toBeVisible({ timeout: 10000 });
    await page.click('#totpToggleBtn');
    await expect(page.locator('#totpEnroll')).toBeVisible({ timeout: 10000 });
    await page.fill('#totpCode', totpCode(secret));
    await page.click('#totpConfirmBtn');
    await expect(page.locator('#totpEnroll')).toBeHidden({ timeout: 10000 });
    activeSecret = null;
  } catch (err) {
    // A failed safety net must not mask the original failure; surface both.
    console.error('totp cleanup failed:', err);
    throw err;
  }
});
