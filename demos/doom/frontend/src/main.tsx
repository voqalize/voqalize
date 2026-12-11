/**
 * An Audience with Doom: a live voice audience with Doctor Doom, whose voice
 * drives a throne room through typed actions. Unlisted; served at /demos/doom.
 *
 * One page, four ways in, by hash:
 * - (none)    the real thing: the gate, then a call.
 * - #preview  the approved look-dev show on its scripted timeline, with no call.
 * - #crowd    the court's screen: who is before the throne, Doom's
 *             proclamations, the leaderboard. A second window on this device.
 * - #crest?…  a phone that scanned the Verdict's QR: the crest, drawn here.
 * - #diag     any of the above with an on-screen diagnostics panel (diag.ts).
 */

import { installDiag } from './diag';
import './scene/style.css';
import './scene/screens.css';
import { consent } from './consent';
import { bootCrowd } from './crowd';
import { crestFontsReady, crestFromHash, drawCrest } from './crest';

// first, so a failure while the hall is built is on the #diag panel too
installDiag();

const hash = location.hash;
const crest = crestFromHash(hash);

if (hash === '#crowd') {
  bootCrowd();
} else if (crest) {
  bootCrestPage();
} else {
  const preview = hash === '#preview' || new URLSearchParams(location.search).get('preview') === '1';
  void import('./scene/doom.js').then(({ bootDoom }) => bootDoom({ mode: preview ? 'preview' : 'live', canEnter: preview ? () => true : consent.get }));
  // The call (React, the client, the avatar loader) loads beside the scene, not before it.
  if (!preview) void mountCall();
}

async function mountCall() {
  const [{ createRoot }, { CallApp }] = await Promise.all([import('react-dom/client'), import('./Call')]);
  createRoot(document.getElementById('root')!).render(<CallApp />);
}

async function bootCrestPage() {
  document.body.classList.add('crest-mode');
  document.title = `${crest!.address_as}: ${crest!.title}`;
  const page = document.createElement('main');
  page.id = 'crest-page';
  document.body.appendChild(page);
  await crestFontsReady();
  const c = document.createElement('canvas');
  drawCrest(c, crest!);
  const url = c.toDataURL('image/png');
  const img = document.createElement('img');
  img.src = url;
  img.alt = `${crest!.address_as}, ${crest!.title}, ${crest!.score} of ${crest!.total}`;
  const tip = document.createElement('p');
  tip.textContent = 'Press and hold the crest to save it';
  const save = document.createElement('a');
  save.href = url;
  save.download = `doom-crest-${crest!.address_as.replace(/[^\w-]+/g, '-').toLowerCase() || 'you'}.png`;
  save.textContent = 'Save crest';
  page.append(img, tip, save);
}
