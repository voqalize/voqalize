import { FileAudio, FileImage, FileText, FileVideo, File as FileIcon, Lock, Trash2, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { type Evidence, MAX_FILES, fmtBytes, useIntake } from "../store";

function Icon({ type }: { type: string }) {
  if (type.startsWith("image/")) return <FileImage size={22} />;
  if (type.startsWith("audio/")) return <FileAudio size={22} />;
  if (type.startsWith("video/")) return <FileVideo size={22} />;
  if (type.includes("pdf") || type.startsWith("text/") || type.includes("word") || type.includes("sheet")) return <FileText size={22} />;
  return <FileIcon size={22} />;
}

const kindWord = (e: Evidence) => {
  const t = e.type;
  if (t.startsWith("image/")) return "Image";
  if (t.includes("pdf")) return "PDF";
  if (t.startsWith("audio/")) return "Audio";
  if (t.startsWith("video/")) return "Video";
  const ext = e.name.split(".").pop();
  return ext && ext !== e.name ? ext.toUpperCase() : "File";
};

/** Evidence: drop or pick files; they stay in this browser with the report. Or describe what exists. */
export function EvidenceStep() {
  const evidence = useIntake((s) => s.evidence);
  const note = useIntake((s) => s.evidenceNote);
  const { addFiles, removeEvidence, setEvidenceNote } = useIntake.getState();
  const input = useRef<HTMLInputElement>(null);
  const [over, setOver] = useState(false);
  const [refused, setRefused] = useState<string[]>([]);
  const take = (list: FileList | null) => {
    if (!list?.length) return;
    setRefused(addFiles([...list]).refused);
  };
  return (
    <div className="evidence-step" data-field="evidence">
      <div
        className={`dropzone${over ? " is-over" : ""}`}
        role="button"
        tabIndex={0}
        aria-label="Add files: drop them here or press to choose"
        aria-describedby="hint-evidence"
        data-stage-thing="evidence:drop"
        onClick={() => input.current?.click()}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            input.current?.click();
          }
        }}
        onDragOver={(e) => {
          e.preventDefault();
          setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(e) => {
          e.preventDefault();
          setOver(false);
          take(e.dataTransfer.files);
        }}
      >
        <Upload size={22} aria-hidden />
        <p>
          <strong>Drop files here</strong> or choose from your device
        </p>
        <p className="dropzone-note">
          <Lock size={12} aria-hidden /> Files stay in this browser with your report. Up to {MAX_FILES}.
        </p>
        <input ref={input} type="file" multiple hidden onChange={(e) => (take(e.target.files), (e.target.value = ""))} />
      </div>
      {refused.length ? (
        <p className="form-error" role="alert">
          Not added: {refused.join("; ")}.
        </p>
      ) : null}
      {evidence.length ? (
        <ul className="file-grid">
          {evidence.map((e, i) => (
            <li key={e.id} className={`file-card${e.lost ? " is-lost" : ""}`} data-stage-thing={`evidence:file:${i}`}>
              <div className="file-thumb">{e.url && e.type.startsWith("image/") ? <img src={e.url} alt="" /> : <Icon type={e.type} />}</div>
              <div className="file-text">
                <p className="file-name" title={e.name}>
                  {e.name}
                </p>
                <p className="file-meta">{e.lost ? "Add it again: files are not kept across a reload" : `${kindWord(e)}, ${fmtBytes(e.size)}`}</p>
              </div>
              <button type="button" className="icon-btn" aria-label={`Remove ${e.name}`} onClick={() => removeEvidence(e.id)}>
                <Trash2 size={15} />
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      <label className="field is-wide">
        <span>Evidence you can't upload (optional)</span>
        <textarea rows={2} data-field="evidence_described" value={note} placeholder="Chats on my phone, the register at the gate, CCTV near the loading bay…" onChange={(e) => setEvidenceNote(e.target.value)} />
      </label>
    </div>
  );
}
