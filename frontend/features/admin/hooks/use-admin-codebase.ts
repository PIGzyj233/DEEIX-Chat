"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import {
  listCodeRepositories,
  syncCodeRepository,
} from "@/features/admin/api";
import type { CodeRepositoryView } from "@/features/admin/api/codebase.types";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";

export const CODEBASE_SORT_OPTIONS = [
  { labelKey: "sort.idDesc", value: "id_desc" },
  { labelKey: "sort.idAsc", value: "id_asc" },
  { labelKey: "sort.nameAsc", value: "name_asc" },
  { labelKey: "sort.updatedDesc", value: "updated_desc" },
] as const;

export type CodebaseSortValue = (typeof CODEBASE_SORT_OPTIONS)[number]["value"];

type CodebaseSheetState =
  | { open: false }
  | { open: true; mode: "create" }
  | { open: true; mode: "edit"; target: CodeRepositoryView };

type UseAdminCodebaseState = {
  loading: boolean;
  total: number;
  query: string;
  setQuery: (value: string) => void;
  sortValue: CodebaseSortValue;
  setSortValue: (value: CodebaseSortValue) => void;
  page: number;
  setPage: (value: number) => void;
  pageSize: number;
  setPageSize: (value: number) => void;
  pageCount: number;
  safePage: number;
  items: CodeRepositoryView[];
  syncingIDs: Set<string>;
  sheetState: CodebaseSheetState;
  deleteTarget: CodeRepositoryView | null;
  indexesTarget: CodeRepositoryView | null;
  indexesOpen: boolean;
  wikiTarget: CodeRepositoryView | null;
  wikiOpen: boolean;
  searchTarget: CodeRepositoryView | null;
  searchOpen: boolean;
  load: (options?: { silent?: boolean }) => Promise<void>;
  handleOpenCreate: () => void;
  closeSheet: () => void;
  handleEdit: (item: CodeRepositoryView) => void;
  handleSync: (item: CodeRepositoryView) => Promise<void>;
  handleDelete: (item: CodeRepositoryView) => void;
  closeDelete: () => void;
  handleOpenIndexes: (item: CodeRepositoryView) => void;
  closeIndexes: () => void;
  handleOpenWiki: (item: CodeRepositoryView) => void;
  closeWiki: () => void;
  handleOpenSearch: (item: CodeRepositoryView) => void;
  closeSearch: () => void;
  handleSheetSuccess: (item: CodeRepositoryView) => void;
  handleDeleted: (id: string) => void;
};

export function useAdminCodebase(): UseAdminCodebaseState {
  const t = useTranslations("adminCodebase.toast");
  const resolveErrorMessage = useLocalizedErrorMessage();

  const [items, setItems] = React.useState<CodeRepositoryView[]>([]);
  const [total, setTotal] = React.useState(0);
  const [loading, setLoading] = React.useState(true);
  const [syncingIDs, setSyncingIDs] = React.useState<Set<string>>(new Set());

  const [query, setQuery] = React.useState("");
  const [debouncedQuery, setDebouncedQuery] = React.useState("");
  const [sortValue, setSortValue] = React.useState<CodebaseSortValue>("id_desc");
  const [, startTransition] = React.useTransition();

  const [page, setPageState] = React.useState(1);
  const [pageSize, setPageSizeState] = React.useState(25);

  const [sheetState, setSheetState] = React.useState<CodebaseSheetState>({ open: false });
  const [deleteTarget, setDeleteTarget] = React.useState<CodeRepositoryView | null>(null);
  const [indexesTarget, setIndexesTarget] = React.useState<CodeRepositoryView | null>(null);
  const [indexesOpen, setIndexesOpen] = React.useState(false);
  const [wikiTarget, setWikiTarget] = React.useState<CodeRepositoryView | null>(null);
  const [wikiOpen, setWikiOpen] = React.useState(false);
  const [searchTarget, setSearchTarget] = React.useState<CodeRepositoryView | null>(null);
  const [searchOpen, setSearchOpen] = React.useState(false);

  const requestSeqRef = React.useRef(0);
  const pollingSinceRef = React.useRef<Map<string, number>>(new Map());

  React.useEffect(() => {
    const timer = window.setTimeout(() => setDebouncedQuery(query.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [query]);

  React.useEffect(() => {
    setPageState(1);
  }, [debouncedQuery, sortValue]);

  const load = React.useCallback(async (options: { silent?: boolean } = {}) => {
    const seq = ++requestSeqRef.current;
    if (!options.silent) {
      setLoading(true);
    }
    try {
      const token = await resolveAccessToken();
      const result = await listCodeRepositories(token, { page, pageSize });
      if (seq !== requestSeqRef.current) return;
      startTransition(() => {
        // Client-side filter by query and sort
        const lower = debouncedQuery.toLowerCase();
        const filtered = lower
          ? result.results.filter(
              (r) =>
                r.name.toLowerCase().includes(lower) ||
                r.remoteURL.toLowerCase().includes(lower),
            )
          : result.results;
        setItems(filtered);
        setTotal(result.total);
      });
    } catch {
      if (!options.silent) {
        toast.error(t("loadFailed"));
      }
    } finally {
      if (seq === requestSeqRef.current && !options.silent) setLoading(false);
    }
  }, [debouncedQuery, page, pageSize, t]);

  React.useEffect(() => {
    void load();
  }, [load]);

  React.useEffect(() => {
    const now = Date.now();
    let shouldPoll = false;
    for (const item of items) {
      if (item.syncStatus === "syncing") {
        if (!pollingSinceRef.current.has(item.id)) {
          pollingSinceRef.current.set(item.id, now);
        }
        const startedAt = pollingSinceRef.current.get(item.id) ?? now;
        if (now - startedAt < 10 * 60 * 1000) {
          shouldPoll = true;
        }
      } else {
        pollingSinceRef.current.delete(item.id);
      }
    }
    if (!shouldPoll) return;
    const timer = window.setTimeout(() => {
      void load({ silent: true });
    }, 2000);
    return () => window.clearTimeout(timer);
  }, [items, load]);

  const pageCount = Math.max(1, Math.ceil(total / pageSize));
  const safePage = Math.min(page, pageCount);

  const setPage = React.useCallback((v: number) => setPageState(v), []);
  const setPageSize = React.useCallback((v: number) => {
    setPageSizeState(v);
    setPageState(1);
  }, []);

  function handleOpenCreate() {
    setSheetState({ open: true, mode: "create" });
  }
  function closeSheet() {
    setSheetState({ open: false });
  }
  function handleEdit(item: CodeRepositoryView) {
    setSheetState({ open: true, mode: "edit", target: item });
  }

  async function handleSync(item: CodeRepositoryView) {
    if (syncingIDs.has(item.id)) return;
    setSyncingIDs((prev) => new Set(prev).add(item.id));
    try {
      const token = await resolveAccessToken();
      await syncCodeRepository(token, item.id);
      toast.success(t("syncStarted"));
      await load({ silent: true });
    } catch (error) {
      toast.error(t("syncFailed"), { description: resolveErrorMessage(error) });
    } finally {
      setSyncingIDs((prev) => {
        const next = new Set(prev);
        next.delete(item.id);
        return next;
      });
    }
  }

  function handleDelete(item: CodeRepositoryView) {
    setDeleteTarget(item);
  }
  function closeDelete() {
    setDeleteTarget(null);
  }

  function handleOpenIndexes(item: CodeRepositoryView) {
    setIndexesTarget(item);
    setIndexesOpen(true);
  }
  function closeIndexes() {
    setIndexesOpen(false);
    setIndexesTarget(null);
  }

  function handleOpenWiki(item: CodeRepositoryView) {
    setWikiTarget(item);
    setWikiOpen(true);
  }
  function closeWiki() {
    setWikiOpen(false);
    setWikiTarget(null);
  }

  function handleOpenSearch(item: CodeRepositoryView) {
    setSearchTarget(item);
    setSearchOpen(true);
  }
  function closeSearch() {
    setSearchOpen(false);
    setSearchTarget(null);
  }

  function handleSheetSuccess(item: CodeRepositoryView) {
    setItems((prev) => {
      const idx = prev.findIndex((r) => r.id === item.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = item;
        return next;
      }
      setTotal((c) => c + 1);
      return [item, ...prev];
    });
  }

  function handleDeleted(id: string) {
    setItems((prev) => prev.filter((r) => r.id !== id));
    setTotal((c) => Math.max(0, c - 1));
  }

  return {
    loading,
    total,
    query,
    setQuery,
    sortValue,
    setSortValue,
    page,
    setPage,
    pageSize,
    setPageSize,
    pageCount,
    safePage,
    items,
    syncingIDs,
    sheetState,
    deleteTarget,
    indexesTarget,
    indexesOpen,
    wikiTarget,
    wikiOpen,
    searchTarget,
    searchOpen,
    load,
    handleOpenCreate,
    closeSheet,
    handleEdit,
    handleSync,
    handleDelete,
    closeDelete,
    handleOpenIndexes,
    closeIndexes,
    handleOpenWiki,
    closeWiki,
    handleOpenSearch,
    closeSearch,
    handleSheetSuccess,
    handleDeleted,
  };
}
