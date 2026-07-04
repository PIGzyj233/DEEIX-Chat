"use client";

import { useLocale, useTranslations } from "next-intl";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Table,
  TableBody,
  TableCell,
  TableEmptyRow,
  TableHead,
  TableHeader,
  TableLoadingRow,
  TableRow,
} from "@/components/ui/table";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  GitBranch,
  MoreHorizontal,
  Pencil,
  RefreshCw,
  Search,
  Layers,
  BookOpen,
  Trash2,
} from "lucide-react";
import type { CodeRepositoryView, CodebaseSyncPhase, CodebaseSyncStatus } from "@/features/admin/api/codebase.types";

function formatRelativeTime(value: string, locale: string): string {
  if (!value) return "-";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "-";
  return new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

function SyncStatusBadge({ status }: { status: CodebaseSyncStatus }) {
  const t = useTranslations("adminCodebase.syncStatus");
  const variantMap: Record<CodebaseSyncStatus, "default" | "secondary" | "destructive"> = {
    idle: "secondary",
    syncing: "default",
    error: "destructive",
  };
  return <Badge variant={variantMap[status]}>{t(status)}</Badge>;
}

function SyncPhaseText({ phase, message }: { phase: CodebaseSyncPhase; message: string }) {
  const t = useTranslations("adminCodebase.syncPhase");
  if (!phase && !message) return null;
  const label = message || t(phase as "queued" | "cloning" | "fetching" | "complete" | "failed");
  return <div className="mt-1 max-w-[160px] truncate text-[11px] text-muted-foreground" title={label}>{label}</div>;
}

type CodebaseTableProps = {
  items: CodeRepositoryView[];
  loading: boolean;
  syncingIDs: Set<string>;
  onEdit: (item: CodeRepositoryView) => void;
  onSync: (item: CodeRepositoryView) => void;
  onIndexes: (item: CodeRepositoryView) => void;
  onWiki: (item: CodeRepositoryView) => void;
  onSearch: (item: CodeRepositoryView) => void;
  onDelete: (item: CodeRepositoryView) => void;
};

export function CodebaseTable({
  items,
  loading,
  syncingIDs,
  onEdit,
  onSync,
  onIndexes,
  onWiki,
  onSearch,
  onDelete,
}: CodebaseTableProps) {
  const t = useTranslations("adminCodebase");
  const locale = useLocale();

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-[180px]">{t("table.name")}</TableHead>
          <TableHead>{t("table.url")}</TableHead>
          <TableHead className="w-[120px]">{t("table.branch")}</TableHead>
          <TableHead className="w-[170px]">{t("table.syncStatus")}</TableHead>
          <TableHead className="w-[150px]">{t("table.updatedAt")}</TableHead>
          <TableHead className="w-[60px]">{t("table.actions")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {loading ? (
          <TableLoadingRow colSpan={6} />
        ) : items.length === 0 ? (
          <TableEmptyRow colSpan={6}>{t("table.empty")}</TableEmptyRow>
        ) : (
          items.map((item) => {
            const isSyncing = syncingIDs.has(item.id);
            return (
              <TableRow key={item.id}>
                <TableCell className="font-medium">
                  <div className="truncate max-w-[175px]" title={item.name}>
                    {item.name}
                  </div>
                  {item.description ? (
                    <div className="truncate max-w-[175px] text-xs text-muted-foreground" title={item.description}>
                      {item.description}
                    </div>
                  ) : null}
                </TableCell>

                <TableCell>
                  <div className="truncate max-w-[280px] font-mono text-xs text-muted-foreground" title={item.remoteURL}>
                    {item.remoteURL}
                  </div>
                </TableCell>

                <TableCell>
                  <div className="flex items-center gap-1 text-xs">
                    <GitBranch className="size-3 shrink-0 text-muted-foreground" />
                    <span>{item.defaultBranch || "main"}</span>
                  </div>
                </TableCell>

                <TableCell>
                  <SyncStatusBadge status={item.syncStatus} />
                  <SyncPhaseText phase={item.syncPhase} message={item.syncMessage} />
                  {item.syncError ? (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <span className="ml-1 cursor-help text-xs text-destructive underline decoration-dotted">
                          !
                        </span>
                      </TooltipTrigger>
                      <TooltipContent className="max-w-[240px] text-xs">
                        {item.syncError}
                      </TooltipContent>
                    </Tooltip>
                  ) : null}
                </TableCell>

                <TableCell className="text-xs text-muted-foreground">
                  {item.lastSyncedAt
                    ? formatRelativeTime(item.lastSyncedAt, locale)
                    : t("table.neverSynced")}
                </TableCell>

                <TableCell>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon" className="size-7">
                        <MoreHorizontal className="size-4" />
                        <span className="sr-only">{t("table.actions")}</span>
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onClick={() => onEdit(item)}>
                        <Pencil className="mr-2 size-3.5" />
                        {t("actions.edit")}
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        disabled={isSyncing || item.syncStatus === "syncing"}
                        onClick={() => onSync(item)}
                      >
                        <RefreshCw className={`mr-2 size-3.5 ${isSyncing ? "animate-spin" : ""}`} />
                        {isSyncing ? t("actions.syncing") : t("actions.sync")}
                      </DropdownMenuItem>
                      <DropdownMenuItem onClick={() => onIndexes(item)}>
                        <Layers className="mr-2 size-3.5" />
                        {t("actions.indexes")}
                      </DropdownMenuItem>
                      <DropdownMenuItem onClick={() => onWiki(item)}>
                        <BookOpen className="mr-2 size-3.5" />
                        {t("actions.wiki")}
                      </DropdownMenuItem>
                      <DropdownMenuItem onClick={() => onSearch(item)}>
                        <Search className="mr-2 size-3.5" />
                        {t("actions.search")}
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        variant="destructive"
                        onClick={() => onDelete(item)}
                      >
                        <Trash2 className="mr-2 size-3.5" />
                        {t("actions.delete")}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </TableCell>
              </TableRow>
            );
          })
        )}
      </TableBody>
    </Table>
  );
}
