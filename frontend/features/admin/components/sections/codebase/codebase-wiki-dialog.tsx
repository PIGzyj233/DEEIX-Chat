"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";
import { BookOpen, FileText, GitBranch, RefreshCw } from "lucide-react";

import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import {
  getCodeRepositoryWikiPage,
  listCodeRepositoryWikiPages,
} from "@/features/admin/api";
import type {
  CodeRepositoryView,
  RepositoryIndexView,
  WikiPageView,
} from "@/features/admin/api/codebase.types";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";
import { StreamdownRender } from "@/shared/components/markdown/streamdown-render";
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
import { cn } from "@/lib/utils";

type CodebaseWikiDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  repository: CodeRepositoryView | null;
};

function pageIcon(kind: WikiPageView["kind"]) {
  if (kind === "file") return <FileText className="size-3.5 shrink-0" />;
  return <BookOpen className="size-3.5 shrink-0" />;
}

function statusVariant(status: string): "default" | "secondary" | "destructive" | "outline" {
  if (status === "ready") return "default";
  if (status === "failed") return "destructive";
  if (status === "unavailable") return "outline";
  return "secondary";
}

export function CodebaseWikiDialog({
  open,
  onOpenChange,
  repository,
}: CodebaseWikiDialogProps) {
  const t = useTranslations("adminCodebase");
  const resolveErrorMessage = useLocalizedErrorMessage();

  const [branch, setBranch] = useState("");
  const [index, setIndex] = useState<RepositoryIndexView | null>(null);
  const [pages, setPages] = useState<WikiPageView[]>([]);
  const [selectedKey, setSelectedKey] = useState("");
  const [selectedPage, setSelectedPage] = useState<WikiPageView | null>(null);
  const [loading, setLoading] = useState(false);
  const [pageLoading, setPageLoading] = useState(false);

  const selectedSummary = useMemo(
    () => pages.find((page) => page.pageKey === selectedKey) ?? null,
    [pages, selectedKey],
  );

  const loadPages = useCallback(async () => {
    if (!repository) return;
    setLoading(true);
    try {
      const token = await resolveAccessToken();
      const resp = await listCodeRepositoryWikiPages(
        token,
        repository.id,
        branch.trim() || undefined,
      );
      setIndex(resp.index);
      setPages(resp.pages);
      const next = resp.pages.find((page) => page.pageKey === "overview") ?? resp.pages[0] ?? null;
      setSelectedKey(next?.pageKey ?? "");
      setSelectedPage(next?.markdown ? next : null);
    } catch (error) {
      toast.error(t("toast.wikiLoadFailed"), {
        description: resolveErrorMessage(error),
      });
      setIndex(null);
      setPages([]);
      setSelectedKey("");
      setSelectedPage(null);
    } finally {
      setLoading(false);
    }
  }, [branch, repository, resolveErrorMessage, t]);

  useEffect(() => {
    if (open && repository) {
      setBranch(repository.defaultBranch ?? "");
      setIndex(null);
      setPages([]);
      setSelectedKey("");
      setSelectedPage(null);
    }
  }, [open, repository]);

  useEffect(() => {
    if (open && repository && branch) {
      void loadPages();
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, repository?.id]);

  useEffect(() => {
    if (!repository || !selectedKey) return;
    const summary = selectedSummary;
    if (summary?.markdown) {
      setSelectedPage(summary);
      return;
    }
    let cancelled = false;
    setPageLoading(true);
    void (async () => {
      try {
        const token = await resolveAccessToken();
        const page = await getCodeRepositoryWikiPage(
          token,
          repository.id,
          selectedKey,
          branch.trim() || undefined,
        );
        if (!cancelled) setSelectedPage(page);
      } catch (error) {
        if (!cancelled) {
          toast.error(t("toast.wikiPageLoadFailed"), {
            description: resolveErrorMessage(error),
          });
        }
      } finally {
        if (!cancelled) setPageLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [branch, repository, resolveErrorMessage, selectedKey, selectedSummary, t]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex h-[82vh] max-w-6xl flex-col p-0">
        <DialogHeader className="shrink-0 px-6 pt-6 pb-0">
          <DialogTitle>
            {t("wikiDialog.title", { name: repository?.name ?? "" })}
          </DialogTitle>
        </DialogHeader>

        <div className="shrink-0 border-b px-6 py-3">
          <div className="flex items-end gap-2">
            <div className="w-[220px] space-y-1.5">
              <Label htmlFor="wiki-branch">{t("searchDialog.branchLabel")}</Label>
              <div className="relative">
                <GitBranch className="pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id="wiki-branch"
                  value={branch}
                  onChange={(e) => setBranch(e.target.value)}
                  placeholder={repository?.defaultBranch || "main"}
                  className="h-8 pl-7 font-mono text-xs"
                />
              </div>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={loading || !branch.trim()}
              onClick={() => void loadPages()}
              className="h-8 gap-1 text-xs"
            >
              {loading ? (
                <SpinnerLabel>{t("wikiDialog.loading")}</SpinnerLabel>
              ) : (
                <>
                  <RefreshCw className="size-3.5" />
                  {t("wikiDialog.reload")}
                </>
              )}
            </Button>
            {index ? (
              <div className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                <Badge variant={statusVariant(index.wikiStatus)}>
                  {t(`indexStatus.${index.wikiStatus}` as const)}
                </Badge>
                <Badge variant={statusVariant(index.semanticStatus)}>
                  {t("wikiDialog.semantic", {
                    status: t(`indexStatus.${index.semanticStatus}` as const),
                  })}
                </Badge>
              </div>
            ) : null}
          </div>
        </div>

        <div className="grid min-h-0 flex-1 grid-cols-[260px_minmax(0,1fr)]">
          <div className="min-h-0 border-r">
            <div className="h-full overflow-y-auto p-2">
              {loading ? (
                <div className="px-2 py-6 text-xs text-muted-foreground">
                  {t("wikiDialog.loading")}
                </div>
              ) : pages.length === 0 ? (
                <div className="px-2 py-6 text-xs text-muted-foreground">
                  {t("wikiDialog.empty")}
                </div>
              ) : (
                <div className="space-y-1">
                  {pages.map((page) => (
                    <button
                      key={page.pageKey}
                      type="button"
                      onClick={() => setSelectedKey(page.pageKey)}
                      className={cn(
                        "flex w-full items-start gap-2 rounded-md px-2 py-2 text-left text-xs transition-colors",
                        selectedKey === page.pageKey
                          ? "bg-muted text-foreground"
                          : "text-muted-foreground hover:bg-muted/60 hover:text-foreground",
                      )}
                    >
                      {pageIcon(page.kind)}
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium">{page.title || page.pageKey}</span>
                        <span className="block truncate font-mono text-[10px]">{page.pageKey}</span>
                      </span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="min-h-0 overflow-y-auto px-6 py-5">
            {pageLoading ? (
              <div className="text-sm text-muted-foreground">
                <SpinnerLabel>{t("wikiDialog.loadingPage")}</SpinnerLabel>
              </div>
            ) : selectedPage ? (
              <div className="mx-auto max-w-3xl space-y-4">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant="outline">{selectedPage.kind}</Badge>
                  {selectedPage.path ? (
                    <span className="font-mono text-xs text-muted-foreground">{selectedPage.path}</span>
                  ) : null}
                </div>
                <StreamdownRender
                  content={selectedPage.markdown}
                  className="text-sm"
                />
              </div>
            ) : (
              <div className="text-sm text-muted-foreground">
                {t("wikiDialog.selectPage")}
              </div>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
