// One Call in the search results: what it was, and play, download, bookmark
// and share.
import { ChevronDown, Download, Play, Star } from "lucide-react";
import { audioPlayer } from "@/shared/services/audio/player";
import { sanitizeDownloadFilename } from "@/shared/services/download/filename";
import { formatCallLength } from "@/shared/utils/callLength";
import type { CallSearchResult } from "../callsSlice";
import { ShareCallButton } from "./ShareCallButton";
import { formatTalkgroupLabelName, searchResultToCall } from "./searchFilters";

function formatWhen(unix: number): string {
  const d = new Date(unix * 1000);
  const date = d.toLocaleDateString([], { month: "short", day: "numeric" });
  return `${date} ${d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`;
}

function downloadCall(call: CallSearchResult) {
  const a = document.createElement("a");
  a.href = `/api/v1/calls/${call.id}/audio`;
  a.download = sanitizeDownloadFilename(call.audioName, `call-${call.id}.mp3`);
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
}

/** Frequency, Unit, alias, TGID, and error and spike counts when there are any. */
function CallFacts({ call }: { call: CallSearchResult }) {
  return (
    <div className="flex items-center gap-2 text-[11px] text-base-content/40">
      {call.frequency > 0 && <span>{(call.frequency / 1e6).toFixed(4)} MHz</span>}
      {call.source > 0 && <span>UID: {call.source}</span>}
      {call.talkerAlias && <span>{call.talkerAlias}</span>}
      {call.talkgroupId > 0 && <span>TGID: {call.talkgroupId}</span>}
      {(call.errorCount ?? 0) > 0 && <span>E:{call.errorCount}</span>}
      {(call.spikeCount ?? 0) > 0 && <span>S:{call.spikeCount}</span>}
    </div>
  );
}

interface TranscriptFoldProps {
  text: string;
  expanded: boolean;
  onToggle: () => void;
}

function TranscriptFold({ text, expanded, onToggle }: TranscriptFoldProps) {
  return (
    <>
      <button
        type="button"
        className="flex items-center gap-1 text-[10px] text-base-content/50 hover:text-base-content/70 mt-0.5"
        onClick={(e) => {
          e.stopPropagation();
          onToggle();
        }}
      >
        <ChevronDown size={12} className={`transition-transform ${expanded ? "rotate-180" : ""}`} />
        Transcription
      </button>
      {expanded && (
        <div className="text-[11px] italic text-base-content/60 whitespace-pre-wrap mt-0.5">
          {text}
        </div>
      )}
    </>
  );
}

export interface CallRowActions {
  bookmarked: boolean;
  /** Signed in: bookmarks, and sharing when the server allows it. */
  canBookmark: boolean;
  canShare: boolean;
  onBookmark: () => void;
}

function BookmarkToggle({ bookmarked, onBookmark }: CallRowActions) {
  return (
    <button
      onClick={(e) => {
        e.stopPropagation();
        onBookmark();
      }}
      className={`btn btn-ghost btn-xs btn-square ${bookmarked ? "text-warning" : ""}`}
      aria-label="Toggle bookmark"
    >
      <Star className={`w-3 h-3 ${bookmarked ? "fill-current" : ""}`} />
    </button>
  );
}

function CallButtons({ call, actions }: { call: CallSearchResult; actions: CallRowActions }) {
  return (
    <div className="flex items-center gap-0.5">
      <button
        onClick={() => audioPlayer.playNow(searchResultToCall(call))}
        className="btn btn-ghost btn-xs btn-square"
        aria-label="Play call"
      >
        <Play className="w-3 h-3" />
      </button>
      <button
        onClick={(e) => {
          e.stopPropagation();
          downloadCall(call);
        }}
        className="btn btn-ghost btn-xs btn-square"
        aria-label="Download call"
      >
        <Download className="w-3 h-3" />
      </button>
      {actions.canBookmark && <BookmarkToggle {...actions} />}
      {actions.canBookmark && actions.canShare && <ShareCallButton callId={call.id} />}
    </div>
  );
}

/** When, how long, and the buttons, on the right of the row. */
function CallSide({ call, actions }: { call: CallSearchResult; actions: CallRowActions }) {
  return (
    <div className="flex shrink-0 flex-col items-end gap-0.5">
      <span className="text-[11px] text-base-content/60">{formatWhen(call.dateTime)}</span>
      {call.duration > 0 && (
        <span className="text-[11px] text-base-content/40">{formatCallLength(call.duration)}</span>
      )}
      <CallButtons call={call} actions={actions} />
    </div>
  );
}

interface SearchCallRowProps {
  call: CallSearchResult;
  actions: CallRowActions;
  expanded: boolean;
  onToggleTranscript: () => void;
}

export default function SearchCallRow({
  call,
  actions,
  expanded,
  onToggleTranscript,
}: SearchCallRowProps) {
  const name = formatTalkgroupLabelName(call.talkgroupLabel, call.talkgroupName, call.talkgroupId);
  return (
    <>
      <div className="min-w-0 flex-1">
        <div className="text-xs font-medium truncate">{name}</div>
        <div className="text-[11px] text-base-content/60 truncate">{call.systemLabel}</div>
        <CallFacts call={call} />
        {call.transcript && (
          <TranscriptFold
            text={call.transcript}
            expanded={expanded}
            onToggle={onToggleTranscript}
          />
        )}
      </div>
      <CallSide call={call} actions={actions} />
    </>
  );
}
