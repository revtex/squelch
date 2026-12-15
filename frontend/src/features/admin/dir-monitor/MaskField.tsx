import { useEffect, useState } from "react";
import { Field, useTestMaskMutation } from "@/features/admin/_shell";
import type { MaskTestResult } from "@/types";
import { MASK_TOKENS } from "./monitors";

interface MaskFieldProps {
  id: string;
  value: string;
  onChange: (value: string) => void;
}

/** The filename mask, with a tester that parses an example name as you type. */
export default function MaskField({ id, value, onChange }: MaskFieldProps) {
  const [example, setExample] = useState("");
  const result = useMaskTest(value.trim(), example.trim());
  return (
    <div className="space-y-2 rounded-box border border-admin-line p-3">
      <MonoField
        id={id}
        label="Filename mask"
        hint="Tokens for the parts of the name that carry the call's details; everything else must match exactly."
        value={value}
        placeholder="#DATE_#TIME_#SYS_#TG"
        onChange={onChange}
      />
      <MonoField
        id={`${id}-example`}
        label="Try it on a filename"
        hint="Paste a real filename from the folder to see what the mask reads from it."
        value={example}
        placeholder="2025-01-15_143022_101_5200.wav"
        onChange={setExample}
      />
      {result && <MaskResult result={result} />}
      <MaskTokenList />
    </div>
  );
}

interface MonoFieldProps extends MaskFieldProps {
  label: string;
  hint: string;
  placeholder: string;
}

/** A labelled text box in a fixed-width font, for masks and file names. */
function MonoField({ id, label, hint, value, placeholder, onChange }: MonoFieldProps) {
  return (
    <Field htmlFor={id} label={label} hint={hint}>
      <input
        id={id}
        type="text"
        className="input w-full font-mono text-sm"
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

interface Tested {
  mask: string;
  filename: string;
  result: MaskTestResult;
}

/**
 * Asks the server what the mask reads from the filename, 250 ms after the
 * last keystroke. It answers only for what is typed now: null until then.
 */
function useMaskTest(mask: string, filename: string): MaskTestResult | null {
  const [tested, setTested] = useState<Tested | null>(null);
  const [testMask] = useTestMaskMutation();

  useEffect(() => {
    if (!mask || !filename) return;
    let cancelled = false;
    const timer = setTimeout(() => {
      testMask({ mask, filename })
        .unwrap()
        .then((result) => {
          if (!cancelled) setTested({ mask, filename, result });
        })
        .catch(() => undefined);
    }, 250);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [mask, filename, testMask]);

  return tested && tested.mask === mask && tested.filename === filename ? tested.result : null;
}

/** Whether the name matched, and each token's value in token order. */
function MaskResult({ result }: { result: MaskTestResult }) {
  const found = Object.entries(result.values).sort(([a], [b]) => a.localeCompare(b));
  return (
    <div role="status" className={`text-sm ${result.ok ? "text-success" : "text-error"}`}>
      {result.ok ? (
        <span>
          Matches.{" "}
          {found.map(([token, v]) => (
            <span key={token} className="mr-2 inline-block">
              <span className="font-mono">{token}</span> = {v}{" "}
            </span>
          ))}
        </span>
      ) : (
        "The mask does not match that name."
      )}
    </div>
  );
}

function MaskTokenList() {
  return (
    <details>
      <summary className="cursor-pointer select-none text-xs text-base-content-dim">
        Tokens the mask understands
      </summary>
      <dl className="mt-1 grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-xs">
        {MASK_TOKENS.map((t) => (
          <div key={t.token} className="contents">
            <dt className="font-mono">{t.token}</dt>
            <dd className="text-base-content-dim">{t.means}</dd>
          </div>
        ))}
      </dl>
    </details>
  );
}
