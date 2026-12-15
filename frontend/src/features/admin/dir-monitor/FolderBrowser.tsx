import { useCallback, useEffect, useId, useState } from "react";
import { ArrowLeft } from "lucide-react";
import { DetailsPanel, useLazyListServerDirectoriesQuery } from "@/features/admin/_shell";
import { absolutePath } from "./dirMonitorForm";

interface FolderBrowserProps {
  start: string;
  onPick: (path: string) => void;
  onBack: () => void;
  onClose: () => void;
}

/** A step inside the form panel: walk the server's folders and pick one. */
export default function FolderBrowser({ start, onPick, onBack, onClose }: FolderBrowserProps) {
  const listing = useFolderListing(start.startsWith("/") ? start : "/");
  return (
    <DetailsPanel
      title="Pick a folder"
      subtitle="Folders on the server, as the Squelch process sees them."
      size="wide"
      onClose={onClose}
      footer={<BrowserFooter listing={listing} onPick={onPick} onBack={onBack} />}
    >
      <JumpForm listing={listing} />
      {listing.problem && (
        <div role="alert" className="alert alert-error">
          {listing.problem}
        </div>
      )}
      <p className="font-mono text-sm break-all" aria-live="polite">
        {listing.here}
      </p>
      <FolderList listing={listing} />
    </DetailsPanel>
  );
}

interface BrowserFooterProps {
  listing: Listing;
  onPick: (path: string) => void;
  onBack: () => void;
}

/** Back to the form, or use the folder shown, once it has loaded. */
function BrowserFooter({ listing, onPick, onBack }: BrowserFooterProps) {
  return (
    <>
      <button type="button" className="btn btn-ghost" onClick={onBack}>
        <ArrowLeft className="h-4 w-4" aria-hidden="true" />
        Back to the form
      </button>
      <button
        type="button"
        className="btn btn-primary"
        disabled={!listing.data || listing.isFetching}
        onClick={() => onPick(listing.here)}
      >
        Use this folder
      </button>
    </>
  );
}

type Listing = ReturnType<typeof useFolderListing>;

/**
 * The folder being shown and how to move. The first listing is of initial;
 * jump is the path box, which follows each move.
 */
function useFolderListing(initial: string) {
  const [load, { data, isFetching }] = useLazyListServerDirectoriesQuery();
  const [jump, setJump] = useState(initial);
  const [problem, setProblem] = useState<string | null>(null);
  const [first] = useState(initial);

  // Sets no state until the server answers, so it can run from an effect.
  const list = useCallback(
    (target: string) => {
      load({ path: target })
        .unwrap()
        .catch((e: unknown) => setProblem(readError(e)));
    },
    [load],
  );

  useEffect(() => {
    list(first);
  }, [first, list]);

  const go = (path: string) => {
    const target = absolutePath(path);
    setJump(target);
    setProblem(null);
    list(target);
  };

  return { data, isFetching, jump, setJump, problem, go, here: data?.path ?? jump };
}

function readError(e: unknown): string {
  return e instanceof Error && e.message ? e.message : "That folder could not be read.";
}

/** The path box: type a folder and go straight to it. */
function JumpForm({ listing }: { listing: Listing }) {
  const id = useId();
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    listing.go(listing.jump);
  };
  return (
    <form className="join w-full" onSubmit={submit}>
      <input
        id={`${id}-jump`}
        aria-label="Folder path"
        type="text"
        className="input join-item w-full font-mono text-sm"
        value={listing.jump}
        onChange={(e) => listing.setJump(e.target.value)}
      />
      <button type="submit" className="btn join-item" disabled={listing.isFetching}>
        Go
      </button>
    </form>
  );
}

/** The folders inside this one, with a way up. */
function FolderList({ listing }: { listing: Listing }) {
  const { data, isFetching, go } = listing;
  const parent = data?.parent;
  return (
    <ul className="menu max-h-80 w-full overflow-auto rounded-box border border-admin-line p-0">
      {parent && (
        <li>
          <button type="button" onClick={() => go(parent)} disabled={isFetching}>
            ‹ Up one level
          </button>
        </li>
      )}
      {(data?.directories ?? []).map((d) => (
        <li key={d.path}>
          <button
            type="button"
            className="font-mono"
            onClick={() => go(d.path)}
            disabled={isFetching}
          >
            {d.name}
          </button>
        </li>
      ))}
      {data && data.directories.length === 0 && (
        <li className="p-3 text-sm text-base-content-dim">No folders inside this one.</li>
      )}
    </ul>
  );
}
