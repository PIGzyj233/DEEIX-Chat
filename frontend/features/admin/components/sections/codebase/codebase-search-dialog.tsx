"use client";

import { useState, useEffect } from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import { searchCodeRepository } from "@/features/admin/api";
import type {
  CodeRepositoryView,
  CodeUnitView,
  WikiPageView,
} from "@/features/admin/api/codebase.types";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SpinnerLabel } from "@/components/ui/spinner";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Copy, Check } from "lucide-react";

type CopyButtonProps = { text: string };

function CopyButton({ text }: CopyButtonProps) {
  const t = useTranslations("adminCodebase.searchDialog");
  const [copied, setCopied] = useState(false);

  function handleCopy() {
    void navigator.clipboard.writeText(text).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  }

  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      className="size-6 shrink-0"
      onClick={handleCopy}
    >
      {copied ? (
        <Check className="size-3.5 text-green-500" />
      ) : (
        <Copy className="size-3.5" />
      )}
      <span className="sr-only">{copied ? t("copied") : t("copyContent")}</span>
    </Button>
  );
}

function CodeUnitCard({ unit }: { unit: CodeUnitView }) {
  const t = useTranslations("adminCodebase");
  const scorePercent = Math.round((unit.score ?? 0) * 100);

  return (
    <div className="rounded-md border p-3 space-y-2 text-sm">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1 space-y-0.5">
          <div className="flex items-center gap-1.5 flex-wrap">
            <span className="font-mono text-xs font-medium truncate max-w-[340px]" title={unit.filePath}>
              {unit.filePath}
            </span>
            {unit.symbolName ? (
              <span className="text-muted-foreground text-xs">· {unit.symbolName}</span>
            ) : null}
          </div>
          <div className="flex items-center gap-1.5 flex-wrap">
            <Badge variant="outline" className="text-[10px] px-1 py-0">
              {t(`unitType.${unit.unitType}` as const)}
            </Badge>
            {unit.language ? (
              <Badge variant="secondary" className="text-[10px] px-1 py-0">
                {unit.language}
              </Badge>
            ) : null}
            {unit.startLine && unit.endLine ? (
              <span className="text-[10px] text-muted-foreground">
                {t("searchDialog.lines", { start: unit.startLine, end: unit.endLine })}
              </span>
            ) : null}
          </div>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <span className="text-xs text-muted-foreground">{scorePercent}%</span>
          <CopyButton text={unit.rawContent ?? unit.summary ?? ""} />
        </div>
      </div>

      {unit.summary ? (
        <p className="text-xs text-muted-foreground leading-relaxed">{unit.summary}</p>
      ) : null}

      {unit.rawContent ? (
        <pre className="overflow-x-auto rounded bg-muted p-2 text-[11px] leading-relaxed whitespace-pre-wrap max-h-[200px]">
          {unit.rawContent}
        </pre>
      ) : null}
    </div>
  );
}

function WikiResultCard({ page }: { page: WikiPageView }) {
  const scorePercent = page.score > 0 ? Math.round(page.score * 100) : null;
  return (
    <div className="rounded-md border p-3 text-sm">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-1.5">
            <span className="font-medium">{page.title || page.pageKey}</span>
            <Badge variant="outline" className="text-[10px] px-1 py-0">
              {page.kind}
            </Badge>
          </div>
          <div className="truncate font-mono text-xs text-muted-foreground">
            {page.path || page.pageKey}
          </div>
        </div>
        {scorePercent !== null ? (
          <span className="text-xs text-muted-foreground">{scorePercent}%</span>
        ) : null}
      </div>
      {page.markdown ? (
        <p className="mt-2 line-clamp-4 text-xs leading-relaxed text-muted-foreground">
          {page.markdown.replace(/[#*_`>-]/g, " ").trim()}
        </p>
      ) : null}
    </div>
  );
}

type CodebaseSearchDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  repository: CodeRepositoryView | null;
};

export function CodebaseSearchDialog({
  open,
  onOpenChange,
  repository,
}: CodebaseSearchDialogProps) {
  const t = useTranslations("adminCodebase");
  const resolveErrorMessage = useLocalizedErrorMessage();

  const [query, setQuery] = useState("");
  const [branch, setBranch] = useState("");
  const [topK, setTopK] = useState("8");
  const [results, setResults] = useState<CodeUnitView[]>([]);
  const [wikiResults, setWikiResults] = useState<WikiPageView[]>([]);
  const [mode, setMode] = useState("");
  const [reason, setReason] = useState("");
  const [searched, setSearched] = useState(false);
  const [pending, setPending] = useState(false);

  useEffect(() => {
    if (open && repository) {
      setBranch(repository.defaultBranch ?? "");
      setQuery("");
      setResults([]);
      setWikiResults([]);
      setMode("");
      setReason("");
      setSearched(false);
    }
  }, [open, repository]);

  async function handleSearch(e: React.FormEvent) {
    e.preventDefault();
    if (!repository || !query.trim() || pending) return;
    setPending(true);
    setSearched(false);
    try {
      const token = await resolveAccessToken();
      const resp = await searchCodeRepository(token, repository.id, {
        query: query.trim(),
        branch: branch.trim() || undefined,
        top_k: Number(topK) || 8,
      });
      setResults(resp.codeResults ?? resp.results ?? []);
      setWikiResults(resp.wikiResults ?? []);
      setMode(resp.mode);
      setReason(resp.reason);
      setSearched(true);
    } catch (error) {
      toast.error(t("toast.searchFailed"), {
        description: resolveErrorMessage(error),
      });
    } finally {
      setPending(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl h-[80vh] flex flex-col p-0">
        <DialogHeader className="px-6 pt-6 pb-0 shrink-0">
          <DialogTitle>
            {t("searchDialog.title", { name: repository?.name ?? "" })}
          </DialogTitle>
        </DialogHeader>

        <form
          onSubmit={(e) => void handleSearch(e)}
          className="px-6 pt-4 pb-3 border-b shrink-0 space-y-3"
        >
          <div className="space-y-1.5">
            <Label htmlFor="search-query">{t("fields.description")}</Label>
            <Input
              id="search-query"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t("searchDialog.queryPlaceholder")}
              disabled={pending}
              className="text-sm"
            />
          </div>
          <div className="flex gap-3">
            <div className="flex-1 space-y-1.5">
              <Label htmlFor="search-branch">{t("searchDialog.branchLabel")}</Label>
              <Input
                id="search-branch"
                value={branch}
                onChange={(e) => setBranch(e.target.value)}
                placeholder={t("searchDialog.branchPlaceholder")}
                disabled={pending}
                className="font-mono text-sm"
              />
            </div>
            <div className="w-[120px] space-y-1.5">
              <Label htmlFor="search-topk">{t("searchDialog.topKLabel")}</Label>
              <Input
                id="search-topk"
                type="number"
                min={1}
                max={50}
                value={topK}
                onChange={(e) => setTopK(e.target.value)}
                disabled={pending}
                className="text-sm"
              />
            </div>
            <div className="flex items-end">
              <Button type="submit" disabled={pending || !query.trim()}>
                {pending ? (
                  <SpinnerLabel>{t("actions.searching")}</SpinnerLabel>
                ) : (
                  t("actions.runSearch")
                )}
              </Button>
            </div>
          </div>
        </form>

        <div className="flex-1 overflow-y-auto px-6 py-4">
          {!searched ? null : results.length === 0 && wikiResults.length === 0 ? (
            <p className="text-center text-sm text-muted-foreground py-8">
              {t("searchDialog.noResults")}
            </p>
          ) : (
            <div className="space-y-3">
              <div className="flex items-center gap-2">
                {mode ? (
                  <Badge variant={mode === "semantic" ? "default" : "outline"}>
                    {t("searchDialog.mode", { mode })}
                  </Badge>
                ) : null}
                {reason ? (
                  <span className="text-xs text-muted-foreground">{reason}</span>
                ) : null}
              </div>
              {wikiResults.length > 0 ? (
                <div className="space-y-2">
                  <p className="text-xs font-medium text-muted-foreground">
                    {t("searchDialog.wikiResults")}
                  </p>
                  {wikiResults.map((page) => (
                    <WikiResultCard key={page.pageKey} page={page} />
                  ))}
                </div>
              ) : null}
              {results.length > 0 ? (
                <p className="text-xs font-medium text-muted-foreground">
                  {t("searchDialog.codeResults")}
                </p>
              ) : null}
              {results.map((unit, i) => (
                <CodeUnitCard key={`${unit.filePath}-${unit.symbolName ?? ""}-${i}`} unit={unit} />
              ))}
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
