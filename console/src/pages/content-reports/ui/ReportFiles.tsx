import { useState } from 'react';
import { Download, Eye, EyeOff, FileWarning, Loader2, ShieldCheck } from 'lucide-react';
import { reportFileUrl, type ReportFile } from '@/shared/api/content';
import { Button } from '@/shared/ui/button';
import { fileView, formatSize, KIND_LABELS, type FileView } from '../model/files';

function Media({ url, view, name }: { url: string; view: FileView; name: string }) {
  if (view === 'image') return <img src={url} alt={name} className="max-h-96 max-w-full rounded-md border object-contain" />;
  if (view === 'video') return <video src={url} controls preload="metadata" aria-label={name} className="max-h-96 max-w-full rounded-md border" />;
  return <audio src={url} controls preload="metadata" aria-label={name} className="w-full" />;
}

function FileCard({ reportId, file }: { reportId: string; file: ReportFile }) {
  const [shown, setShown] = useState(false);
  const name = file.filename || 'Unnamed file';
  const url = reportFileUrl(reportId, file.n);
  const view = fileView(file.content_type);
  return (
    <li className="flex flex-col gap-2 rounded-md border bg-card p-3" data-testid="report-file">
      <div className="flex flex-wrap items-baseline justify-between gap-2 text-sm">
        <span className="min-w-0 break-all font-medium">{name}</span>
        <span className="text-xs text-muted-foreground">
          {KIND_LABELS[file.kind] ?? file.kind} · {formatSize(file.size)}
        </span>
      </div>
      {file.state === 'checking' && (
        <p role="status" className="inline-flex items-center gap-1 text-xs text-muted-foreground">
          <Loader2 aria-hidden className="size-3 animate-spin" />
          Checking that the file matches what the sender sent. Reload in a minute.
        </p>
      )}
      {file.state === 'failed' && (
        <p className="inline-flex items-start gap-1 text-xs text-destructive">
          <FileWarning aria-hidden className="mt-0.5 size-3 shrink-0" />
          Could not be verified: the stored file does not match what the sender committed to, or it is gone. It is not shown.
        </p>
      )}
      {file.state === 'verified' && (
        <>
          <p className="inline-flex items-center gap-1 text-xs">
            <ShieldCheck aria-hidden className="size-3" />
            Verified: the sender sent this file
          </p>
          {view === 'download' ? (
            <a href={url} download={name} className="inline-flex items-center gap-1 self-start text-sm hover:underline">
              <Download aria-hidden className="size-4" />
              Download ({file.content_type || 'unknown type'})
            </a>
          ) : shown ? (
            <div className="flex flex-col gap-2">
              <Media url={url} view={view} name={name} />
              <Button variant="outline" size="sm" className="self-start" onClick={() => setShown(false)}>
                <EyeOff aria-hidden />
                Hide
              </Button>
            </div>
          ) : (
            <div
              className="flex h-32 flex-col items-center justify-center gap-2 rounded-md border border-dashed bg-muted/60 text-xs text-muted-foreground backdrop-blur"
              data-testid="hidden-file"
            >
              <span>Hidden. It may be disturbing. Opening it is logged.</span>
              <Button variant="outline" size="sm" onClick={() => setShown(true)}>
                <Eye aria-hidden />
                Show
              </Button>
            </div>
          )}
        </>
      )}
    </li>
  );
}

export interface ReportFilesProps {
  reportId: string;
  files: ReportFile[];
  unavailable: boolean;
  released: boolean;
  releasePending?: boolean;
}

export function ReportFiles({ reportId, files, unavailable, released, releasePending = false }: ReportFilesProps) {
  if (!unavailable && files.length === 0 && !released) return null;
  return (
    <section aria-labelledby="files-title" className="flex flex-col gap-2">
      <h2 id="files-title" className="font-semibold">
        Reported files
      </h2>
      {unavailable && (
        <p role="alert" className="text-sm text-destructive">
          The reported files could not be loaded from Messenger. Reload the report to try again.
        </p>
      )}
      {!unavailable && files.length === 0 && released && (
        <p className="text-sm text-muted-foreground">The files were released after the decision and are no longer kept.</p>
      )}
      {releasePending && (
        <p role="status" className="text-sm text-destructive">
          The report is decided, but Messenger did not release these files yet. Opening the report tries again.
        </p>
      )}
      {files.length > 0 && (
        <>
          <p className="text-xs text-muted-foreground">
            Encrypted files of the reported message, opened with the keys the reporter sent. They are kept until the report is decided.
          </p>
          <ul aria-label="Reported files" className="flex flex-col gap-2">
            {files.map((f) => (
              <FileCard key={f.n} reportId={reportId} file={f} />
            ))}
          </ul>
        </>
      )}
    </section>
  );
}
