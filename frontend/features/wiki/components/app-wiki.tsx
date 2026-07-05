"use client";

import * as React from "react";
import { BookOpenText, GitBranch, RefreshCw } from "lucide-react";
import { useTranslations } from "next-intl";

import {
  getCodeRepositoryWikiPage,
  listCodeRepositories,
  listCodeRepositoryWikiPages,
} from "@/shared/api/codebase";
import type { CodeRepositoryView, RepositoryIndexView, WikiPageView } from "@/shared/api/codebase.types";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import { StreamdownRender } from "@/shared/components/markdown/streamdown-render";
import { Button } from "@/components/ui/button";
import { SpinnerLabel } from "@/components/ui/spinner";
import { cn } from "@/lib/utils";

const WIKI_REPOSITORY_PAGE_SIZE = 50;

type WikiLoadState = {
  error: string;
  index: RepositoryIndexView | null;
  loading: boolean;
  page: WikiPageView | null;
  pages: WikiPageView[];
};

function pageLabel(page: WikiPageView) {
  return page.title || page.pageKey || page.path || "Wiki";
}

export function AppWiki() {
  const t = useTranslations("wiki");
  const [repositories, setRepositories] = React.useState<CodeRepositoryView[]>([]);
  const [selectedRepoID, setSelectedRepoID] = React.useState("");
  const [selectedBranch, setSelectedBranch] = React.useState("");
  const [selectedPageKey, setSelectedPageKey] = React.useState("");
  const [repoLoading, setRepoLoading] = React.useState(true);
  const [repoError, setRepoError] = React.useState("");
  const [wikiState, setWikiState] = React.useState<WikiLoadState>({
    error: "",
    index: null,
    loading: false,
    page: null,
    pages: [],
  });

  const selectedRepo = React.useMemo(
    () => repositories.find((item) => item.id === selectedRepoID) ?? null,
    [repositories, selectedRepoID],
  );
  const branchOptions = React.useMemo(() => {
    if (!selectedRepo) {
      return [];
    }
    const values = [selectedRepo.defaultBranch, ...selectedRepo.allowedBranches]
      .map((item) => item.trim())
      .filter(Boolean);
    return Array.from(new Set(values.length > 0 ? values : ["main"]));
  }, [selectedRepo]);

  const loadRepositories = React.useCallback(async () => {
    setRepoLoading(true);
    setRepoError("");
    try {
      const token = await resolveAccessToken();
      if (!token) {
        throw new Error(t("errors.signIn"));
      }
      const data = await listCodeRepositories(token, { page: 1, pageSize: WIKI_REPOSITORY_PAGE_SIZE });
      setRepositories(data.results);
      setSelectedRepoID((current) => current || data.results[0]?.id || "");
    } catch (error) {
      setRepositories([]);
      setRepoError(error instanceof Error ? error.message : t("errors.repositories"));
    } finally {
      setRepoLoading(false);
    }
  }, [t]);

  React.useEffect(() => {
    void loadRepositories();
  }, [loadRepositories]);

  React.useEffect(() => {
    if (!selectedRepo) {
      setSelectedBranch("");
      return;
    }
    setSelectedBranch((current) => current || selectedRepo.defaultBranch || branchOptions[0] || "main");
  }, [branchOptions, selectedRepo]);

  React.useEffect(() => {
    if (!selectedRepoID || !selectedBranch) {
      setWikiState({ error: "", index: null, loading: false, page: null, pages: [] });
      return;
    }
    let cancelled = false;
    async function loadWiki() {
      setWikiState((current) => ({ ...current, error: "", loading: true }));
      try {
        const token = await resolveAccessToken();
        if (!token) {
          throw new Error(t("errors.signIn"));
        }
        const data = await listCodeRepositoryWikiPages(token, selectedRepoID, selectedBranch);
        if (cancelled) {
          return;
        }
        const nextPages = data.pages;
        const nextPageKey =
          nextPages.some((item) => item.pageKey === selectedPageKey)
            ? selectedPageKey
            : nextPages[0]?.pageKey || "";
        let page = nextPages.find((item) => item.pageKey === nextPageKey) ?? null;
        if (page && !page.markdown) {
          page = await getCodeRepositoryWikiPage(token, selectedRepoID, page.pageKey, selectedBranch);
        }
        if (!cancelled) {
          setSelectedPageKey(nextPageKey);
          setWikiState({ error: "", index: data.index, loading: false, page, pages: nextPages });
        }
      } catch (error) {
        if (!cancelled) {
          setWikiState({ error: error instanceof Error ? error.message : t("errors.wiki"), index: null, loading: false, page: null, pages: [] });
        }
      }
    }
    void loadWiki();
    return () => {
      cancelled = true;
    };
  }, [selectedBranch, selectedPageKey, selectedRepoID, t]);

  const onSelectPage = React.useCallback((page: WikiPageView) => {
    setSelectedPageKey(page.pageKey);
    setWikiState((current) => ({ ...current, page }));
  }, []);

  const wikiReady = wikiState.index?.wikiStatus === "ready";

  return (
    <div className="flex h-full min-h-0 w-full min-w-0 flex-1 overflow-hidden">
      <aside className="flex h-full min-h-0 w-full shrink-0 flex-col border-r border-border/45 px-3 py-3 md:w-72 md:basis-72 md:px-2">
        <div className="flex items-center justify-between gap-2 px-2 pb-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2 text-sm font-semibold">
              <BookOpenText className="size-4" strokeWidth={1.8} />
              <span>{t("title")}</span>
            </div>
            <p className="mt-1 truncate text-xs text-muted-foreground">{t("subtitle")}</p>
          </div>
          <Button type="button" variant="ghost" size="icon-sm" onClick={loadRepositories} disabled={repoLoading}>
            <RefreshCw className={cn("size-4", repoLoading && "animate-spin")} strokeWidth={1.7} />
          </Button>
        </div>

        {repoLoading ? (
          <div className="px-2 py-4 text-sm text-muted-foreground">
            <SpinnerLabel>{t("loadingRepositories")}</SpinnerLabel>
          </div>
        ) : repoError ? (
          <div className="px-2 py-4 text-sm text-destructive">{repoError}</div>
        ) : repositories.length === 0 ? (
          <div className="px-2 py-4 text-sm text-muted-foreground">{t("emptyRepositories")}</div>
        ) : (
          <div className="min-h-0 flex-1 overflow-y-auto">
            <div className="space-y-1 px-1 pb-3">
              {repositories.map((repo) => (
                <button
                  key={repo.id}
                  type="button"
                  className={cn(
                    "flex min-h-10 w-full min-w-0 flex-col rounded-md px-2 py-1.5 text-left text-sm transition-colors hover:bg-muted/60",
                    selectedRepoID === repo.id && "bg-muted text-foreground",
                  )}
                  onClick={() => {
                    setSelectedRepoID(repo.id);
                    setSelectedBranch(repo.defaultBranch || repo.allowedBranches[0] || "main");
                    setSelectedPageKey("");
                  }}
                >
                  <span className="truncate font-medium">{repo.name || repo.id}</span>
                  <span className="truncate text-xs text-muted-foreground">{repo.defaultBranch || "main"}</span>
                </button>
              ))}
            </div>

            {selectedRepo ? (
              <div className="border-t border-border/45 px-1 pt-3">
                <label className="mb-1 flex items-center gap-1.5 px-1 text-xs font-medium text-muted-foreground">
                  <GitBranch className="size-3.5" strokeWidth={1.7} />
                  {t("branch")}
                </label>
                <select
                  value={selectedBranch}
                  className="mb-3 h-8 w-full rounded-md border border-border bg-background px-2 text-sm outline-none"
                  onChange={(event) => {
                    setSelectedBranch(event.target.value);
                    setSelectedPageKey("");
                  }}
                >
                  {branchOptions.map((branch) => (
                    <option key={branch} value={branch}>{branch}</option>
                  ))}
                </select>
                <div className="space-y-1">
                  {wikiState.pages.map((page) => (
                    <button
                      key={page.pageKey}
                      type="button"
                      className={cn(
                        "flex min-h-8 w-full min-w-0 items-center rounded-md px-2 text-left text-sm transition-colors hover:bg-muted/60",
                        selectedPageKey === page.pageKey && "bg-muted text-foreground",
                      )}
                      onClick={() => onSelectPage(page)}
                    >
                      <span className="truncate">{pageLabel(page)}</span>
                    </button>
                  ))}
                </div>
              </div>
            ) : null}
          </div>
        )}
      </aside>

      <section className="hidden min-h-0 min-w-0 flex-1 flex-col overflow-hidden md:flex">
        <div className="flex h-14 shrink-0 items-center justify-between border-b border-border/45 px-5">
          <div className="min-w-0">
            <h1 className="truncate text-base font-semibold">{wikiState.page ? pageLabel(wikiState.page) : t("readerTitle")}</h1>
            <p className="truncate text-xs text-muted-foreground">
              {selectedRepo ? `${selectedRepo.name} / ${selectedBranch || selectedRepo.defaultBranch}` : t("readerSubtitle")}
            </p>
          </div>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-6 py-5">
          {wikiState.loading ? (
            <SpinnerLabel>{t("loadingWiki")}</SpinnerLabel>
          ) : wikiState.error ? (
            <div className="text-sm text-destructive">{wikiState.error}</div>
          ) : wikiState.index && !wikiReady ? (
            <div className="text-sm text-muted-foreground">
              {t("notReady", { status: wikiState.index.wikiStatus })}
              {wikiState.index.wikiError ? <div className="mt-2 text-destructive">{wikiState.index.wikiError}</div> : null}
            </div>
          ) : wikiState.page?.markdown ? (
            <StreamdownRender content={wikiState.page.markdown} className="max-w-4xl text-sm" />
          ) : (
            <div className="text-sm text-muted-foreground">{t("emptyWiki")}</div>
          )}
        </div>
      </section>
    </div>
  );
}
