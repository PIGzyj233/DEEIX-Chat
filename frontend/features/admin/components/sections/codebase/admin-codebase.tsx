"use client";

import * as React from "react";
import dynamic from "next/dynamic";
import { Plus } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";
import { TablePagination, TableToolbar } from "@/components/ui/table-tools";
import {
  CODEBASE_SORT_OPTIONS,
  useAdminCodebase,
  type CodebaseSortValue,
} from "@/features/admin/hooks/use-admin-codebase";
import { CodebaseTable } from "./codebase-table";
import { DeleteCodebaseDialog } from "./codebase-delete-dialog";

const CodebaseSheet = dynamic(
  () => import("./codebase-sheet").then((m) => m.CodebaseSheet),
  { ssr: false },
);

const CodebaseIndexesDialog = dynamic(
  () => import("./codebase-indexes-dialog").then((m) => m.CodebaseIndexesDialog),
  { ssr: false },
);

const CodebaseSearchDialog = dynamic(
  () => import("./codebase-search-dialog").then((m) => m.CodebaseSearchDialog),
  { ssr: false },
);

const CodebaseWikiDialog = dynamic(
  () => import("./codebase-wiki-dialog").then((m) => m.CodebaseWikiDialog),
  { ssr: false },
);

export function AdminCodebasePage() {
  const t = useTranslations("adminCodebase");
  const cb = useAdminCodebase();

  return (
    <div className="space-y-3 pb-10">
      <div className="flex h-10 items-center px-1">
        <h3 className="text-sm font-semibold">{t("pageTitle")}</h3>
      </div>

      <TableToolbar
        query={cb.query}
        onQueryChange={cb.setQuery}
        queryPlaceholder={t("table.searchPlaceholder")}
        sort={{
          value: cb.sortValue,
          onValueChange: (v) => cb.setSortValue(v as CodebaseSortValue),
          options: CODEBASE_SORT_OPTIONS.map((o) => ({
            label: t(o.labelKey),
            value: o.value,
          })),
        }}
        loading={cb.loading}
        onRefresh={() => void cb.load()}
      >
        <Button
          type="button"
          size="sm"
          className="h-7 gap-1 text-xs"
          onClick={cb.handleOpenCreate}
          disabled={cb.loading}
        >
          <Plus className="size-3.5 stroke-1" />
          {t("actions.create")}
        </Button>
      </TableToolbar>

      <CodebaseTable
        items={cb.items}
        loading={cb.loading}
        syncingIDs={cb.syncingIDs}
        onEdit={cb.handleEdit}
        onSync={(item) => void cb.handleSync(item)}
        onIndexes={cb.handleOpenIndexes}
        onWiki={cb.handleOpenWiki}
        onSearch={cb.handleOpenSearch}
        onDelete={cb.handleDelete}
      />

      <TablePagination
        total={cb.total}
        page={cb.safePage}
        pageCount={cb.pageCount}
        pageSize={cb.pageSize}
        onPageChange={cb.setPage}
        onPageSizeChange={cb.setPageSize}
        loading={cb.loading}
      />

      {cb.sheetState.open ? (
        <CodebaseSheet
          open
          onOpenChange={(open) => { if (!open) cb.closeSheet(); }}
          mode={cb.sheetState.mode}
          target={cb.sheetState.mode === "edit" ? cb.sheetState.target : null}
          onSuccess={cb.handleSheetSuccess}
        />
      ) : null}

      <DeleteCodebaseDialog
        repository={cb.deleteTarget}
        onClose={cb.closeDelete}
        onDeleted={cb.handleDeleted}
      />

      {cb.indexesOpen ? (
        <CodebaseIndexesDialog
          open
          onOpenChange={(open) => { if (!open) cb.closeIndexes(); }}
          repository={cb.indexesTarget}
        />
      ) : null}

      {cb.searchOpen ? (
        <CodebaseSearchDialog
          open
          onOpenChange={(open) => { if (!open) cb.closeSearch(); }}
          repository={cb.searchTarget}
        />
      ) : null}

      {cb.wikiOpen ? (
        <CodebaseWikiDialog
          open
          onOpenChange={(open) => { if (!open) cb.closeWiki(); }}
          repository={cb.wikiTarget}
        />
      ) : null}
    </div>
  );
}
