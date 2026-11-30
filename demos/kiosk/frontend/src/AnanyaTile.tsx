/**
 * Ananya, at the top of the glass.
 *
 * She is the `ananya` character from `@voqalize/avatar`, named rather than
 * imported, driven entirely by the `avatar` messages Voqalize already sends over
 * the data channel the transcript rides. There is no video track and nothing to
 * configure: the face only renders, the server owns the intent.
 *
 * She holds the top of the screen because the kiosk is driven by voice first.
 * The customer talks to a face, and the answers they could tap instead sit in
 * the tray below her, where a hand reaches — never over her.
 *
 * The package fetches the avatar runtime and her character when the tile mounts,
 * and the pre-call gate covers the wait. Before there is a client to embody at
 * all, the tile wears {@link AnanyaPlate} instead.
 *
 * **Captions are not optional furniture here.** A branch has ambient noise, a
 * kiosk speaker is small, and a customer may be standing beside someone else's
 * conversation — so the sentence Ananya is speaking is printed under her face as
 * she says it, one or two lines, and the demo works with the audio off.
 */

import type { PipecatClient } from '@pipecat-ai/client-js';
import { Avatar } from '@voqalize/avatar/react';
import { TranscriptOverlay } from '@pipecat-ai/voice-ui-kit';
import '@pipecat-ai/voice-ui-kit/styles.scoped';
import type { AmbientPresenceActivity } from '@voqalize/demo-kit';
import { COLOR } from './brand';
import { fontFor, strings, type Language } from './language';

export interface AnanyaTileProps {
  /** The live client. `null` in the moment before the host has built one. */
  client: PipecatClient | null;
  /** What the call is doing, from the same events the ambient ring reads. */
  activity: AmbientPresenceActivity;
  language: Language;
}

export function AnanyaTile({ client, activity, language }: AnanyaTileProps) {
  const copy = strings(language);

  return (
    // `vkui-root` is the whole contract with voice-ui-kit's stylesheet: its
    // variables and utilities apply inside this element and nowhere else. The
    // styles stay outside it — that stylesheet displays a `<style>` it contains.
    <>
      <div className={`vkui-root kiosk-ananya is-${activity}`}>
        <div className="kiosk-ananya-stage">
          <Avatar client={client} character="ananya" aria-label={copy.assistant} />
        </div>
      </div>
      <AnanyaStyles />
    </>
  );
}

/**
 * The tile before there is a call. A monogram rather than a portrait: a still
 * photograph of a face that is about to start moving is an odd promise to make
 * on a totem, and one more binary to keep in step with the package.
 */
export function AnanyaPlate({ language }: { language: Language }) {
  const copy = strings(language);
  return (
    <div className="kiosk-ananya is-offline" role="img" aria-label={copy.assistant}>
      <div className="kiosk-ananya-plate">
        <span className="kiosk-ananya-mark" style={{ fontFamily: fontFor('en') }}>
          T
        </span>
        <span className="kiosk-ananya-name">{copy.assistant}</span>
      </div>
      <AnanyaStyles />
    </div>
  );
}

/** The sentence Ananya is speaking, under her face. */
export function AnanyaCaptions() {
  return (
    <>
      <div className="vkui-root kiosk-ananya-captions">
        <TranscriptOverlay participant="remote" size="sm" />
      </div>
      <AnanyaStyles />
    </>
  );
}

function AnanyaStyles() {
  return (
    <style>{`
      /* No tile of her own: she stands on the glass's own light, not in a frame. */
      .kiosk-ananya {
        position: relative;
        width: 100%;
        height: 100%;
      }
      .kiosk-ananya-stage { position: absolute; inset: 0; }
      .kiosk-ananya-stage > :not(style) { width: 100%; height: 100%; }

      .kiosk-ananya-plate {
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        gap: 12px;
        height: 100%;
      }
      .kiosk-ananya-mark {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 64px;
        height: 64px;
        border-radius: 50%;
        background: ${COLOR.accent};
        color: ${COLOR.brandDeep};
        font-size: 30px;
        font-weight: 700;
      }
      .kiosk-ananya-name { font-size: 16px; font-weight: 600; color: ${COLOR.brand}; }

      .kiosk-ananya-captions { display: flex; width: 100%; }
      .kiosk-ananya-captions > :not(style) {
        max-width: 100%;
        padding: 0;
        background: transparent !important;
        color: ${COLOR.muted} !important;
        font-size: 16px;
        line-height: 1.45;
        text-align: left;
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
      }
      .kiosk-ananya-captions * { background: transparent !important; color: inherit !important; }

    `}</style>
  );
}
