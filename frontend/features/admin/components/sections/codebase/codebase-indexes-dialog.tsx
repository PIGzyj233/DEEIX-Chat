"use client";

import { useState, useEffect, useCallback } from "react";
import { useLocale, useTranslations } from "next-intl";
import { toast } from "sonner";

import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import {
  listCodeRepositoryIndexes,
  triggerCodeRepositoryIndex,
} from "@/features/admin/api";
import type {
  CodeRepositoryView,
  RepositoryIndexView,
  CodebaseIndexStatus,
} from "@/features/admin/api/codebase.types";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SpinnerLabel } from "@/components/ui/spinner";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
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
import { Info, RefreshCw } from "lucide-react";

function formatDateTime(value: string, locale: string): string {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "—";
  return new Intl.DateTimeFormat(locale, {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

function IndexStatusBadge({ status }: { status: CodebaseIndexStatus }) {
  const t = useTranslations("adminCodebase.indexStatus");
  const variantMap: Record<
    CodebaseIndexStatus,
    "default" | "secondary" | "destructive" | "outline"
  > = {
    pending: "outline",
    walking: "secondary",
    summarizing: "secondary",
    embedding: "secondary",
    ready: "default",
    failed: "destructive",
    unavailable: "outline",
  };
  return <Badge variant={variantMap[status]}>{t(status)}</Badge>;
}

type CodebaseIndexesDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  repository: CodeRepositoryView | null;
};

export function CodebaseIndexesDialog({
  open,
  onOpenChange,
  repository,
}: CodebaseIndexesDialogProps) {
  const t = useTranslations("adminCodebase");
  const locale = useLocale();
  const resolveErrorMessage = useLocalizedErrorMessage();

  const [indexes, setIndexes] = useState<RepositoryIndexView[]>([]);
  const [loading, setLoading] = useState(false);
  const [branch, setBranch] = useState("");
  const [triggering, setTriggering] = useState(false);

  const allowedBranches = repository?.allowedBranches ?? [];
  const hasAllowedList = allowedBranches.length > 0;

  const loadIndexes = useCallback(async () => {
    if (!repository) return;
    setLoading(true);
    try {
      const token = await resolveAccessToken();
      const data = await listCodeRepositoryIndexes(token, repository.id);
      setIndexes(Array.isArray(data) ? data : []);
    } catch {
      toast.error(t("toast.indexesLoadFailed"));
    } finally {
      setLoading(false);
    }
  }, [repository, t]);

  useEffect(() => {
    if (open && repository) {
      // Pre-select: default branch if it's in the allowed list (or no restriction)
      const preferred = repository.defaultBranch ?? "";
      if (hasAllowedList) {
        setBranch(allowedBranches.includes(preferred) ? preferred : (allowedBranches[0] ?? ""));
      } else {
        setBranch(preferred);
      }
      void loadIndexes();
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, repository]);

  async function handleTrigger() {
    if (!repository || !branch.trim() || triggering) return;
    setTriggering(true);
    try {
      const token = await resolveAccessToken();
      const newIndex = await triggerCodeRepositoryIndex(token, repository.id, {
        branch: branch.trim(),
      });
      toast.success(t("toast.indexTriggered"));
      setIndexes((prev) => {
        const existing = prev.findIndex((i) => i.branch === newIndex.branch);
        if (existing >= 0) {
          const next = [...prev];
          next[existing] = newIndex;
          return next;
        }
        return [newIndex, ...prev];
      });
      if (!hasAllowedList) {
        setBranch("");
      }
    } catch (error) {
      toast.error(t("toast.indexFailed"), {
        description: resolveErrorMessage(error),
      });
    } finally {
      setTriggering(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl">
        <DialogHeader>
          <DialogTitle>
            {t("indexesDialog.title", { name: repository?.name ?? "" })}
          </DialogTitle>
        </DialogHeader>

        <div className="mt-2 space-y-4">
          {/* Allowed branches info banner */}
          {hasAllowedList ? (
            <div className="flex items-start gap-2 rounded-md border border-border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0" />
              <span>
                {t("indexesDialog.allowedBranchesInfo")}:{" "}
                <span className="font-mono">
                  {allowedBranches.join(", ")}
                </span>
              </span>
            </div>
          ) : (
            <div className="flex items-start gap-2 rounded-md border border-border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0" />
              <span>{t("indexesDialog.noBranchRestriction")}</span>
            </div>
          )}

          {/* Index list */}
          <div className="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("indexesDialog.branch")}</TableHead>
                  <TableHead className="w-[120px]">{t("indexesDialog.status")}</TableHead>
                  <TableHead className="w-[100px]">{t("indexesDialog.files")}</TableHead>
                  <TableHead className="w-[100px]">{t("indexesDialog.units")}</TableHead>
                  <TableHead className="w-[130px]">{t("indexesDialog.startedAt")}</TableHead>
                  <TableHead className="w-[130px]">{t("indexesDialog.completedAt")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableLoadingRow colSpan={6} />
                ) : indexes.length === 0 ? (
                  <TableEmptyRow colSpan={6}>{t("indexesDialog.noIndexes")}</TableEmptyRow>
                ) : (
                  indexes.map((idx) => (
                    <TableRow key={idx.id}>
                      <TableCell className="font-mono text-xs">{idx.branch}</TableCell>
                      <TableCell>
                        <div className="flex flex-col items-start gap-1">
                          <IndexStatusBadge status={idx.wikiStatus} />
                          <Badge variant="outline" className="text-[10px] px-1 py-0">
                            {t("wikiDialog.semantic", {
                              status: t(`indexStatus.${idx.semanticStatus}` as const),
                            })}
                          </Badge>
                        </div>
                      </TableCell>
                      <TableCell className="text-sm">{idx.fileCount ?? "—"}</TableCell>
                      <TableCell className="text-sm">{idx.unitCount ?? "—"}</TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {formatDateTime(idx.startedAt, locale)}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {formatDateTime(idx.completedAt, locale)}
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </div>

          {/* Trigger new index */}
          <div className="rounded-md border p-3 space-y-3">
            <p className="text-sm font-medium">{t("indexesDialog.triggerTitle")}</p>
            <div className="flex items-end gap-2">
              <div className="flex-1 space-y-1.5">
                <Label htmlFor="trigger-branch">{t("fields.branch")}</Label>
                {hasAllowedList ? (
                  <Select
                    value={branch}
                    onValueChange={setBranch}
                    disabled={triggering}
                  >
                    <SelectTrigger id="trigger-branch" className="font-mono text-sm">
                      <SelectValue placeholder={t("indexesDialog.selectBranchPlaceholder")} />
                    </SelectTrigger>
                    <SelectContent>
                      {allowedBranches.map((b) => (
                        <SelectItem key={b} value={b} className="font-mono text-sm">
                          {b}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <Input
                    id="trigger-branch"
                    value={branch}
                    onChange={(e) => setBranch(e.target.value)}
                    placeholder={t("indexesDialog.branchPlaceholder")}
                    disabled={triggering}
                    className="font-mono text-sm"
                  />
                )}
              </div>
              <Button
                type="button"
                disabled={triggering || !branch.trim()}
                onClick={() => void handleTrigger()}
                className="shrink-0"
              >
                {triggering ? (
                  <SpinnerLabel>{t("actions.indexing")}</SpinnerLabel>
                ) : (
                  t("actions.triggerIndex")
                )}
              </Button>
              <Button
                type="button"
                variant="outline"
                size="icon"
                disabled={loading}
                onClick={() => void loadIndexes()}
                className="shrink-0"
              >
                <RefreshCw className={`size-4 ${loading ? "animate-spin" : ""}`} />
                <span className="sr-only">Refresh</span>
              </Button>
            </div>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
