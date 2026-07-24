"use client";

import { useState, useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";
import { CheckCircle2, X, XCircle } from "lucide-react";

import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import { createCodeRepository, preflightCodeRepository, updateCodeRepository } from "@/features/admin/api";
import type {
  CodeRepositoryView,
  CreateCodeRepositoryRequest,
  PreflightCodeRepositoryResult,
  UpdateCodeRepositoryRequest,
} from "@/features/admin/api/codebase.types";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Badge } from "@/components/ui/badge";
import {
  Sheet,
  SheetContent,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { SpinnerLabel } from "@/components/ui/spinner";

// ---------------------------------------------------------------------------
// BranchTagInput — comma/enter-delimited tag input for branch names
// ---------------------------------------------------------------------------

type BranchTagInputProps = {
  value: string[];
  onChange: (value: string[]) => void;
  placeholder: string;
  disabled?: boolean;
};

function BranchTagInput({ value, onChange, placeholder, disabled }: BranchTagInputProps) {
  const [inputValue, setInputValue] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);

  function addBranch(raw: string) {
    const branch = raw.trim();
    if (!branch || value.includes(branch)) {
      setInputValue("");
      return;
    }
    onChange([...value, branch]);
    setInputValue("");
  }

  function removeBranch(branch: string) {
    onChange(value.filter((b) => b !== branch));
  }

  function handleKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addBranch(inputValue);
    } else if (e.key === "Backspace" && inputValue === "" && value.length > 0) {
      onChange(value.slice(0, -1));
    }
  }

  function handleBlur() {
    if (inputValue.trim()) {
      addBranch(inputValue);
    }
  }

  return (
    <div
      className="flex min-h-9 cursor-text flex-wrap gap-1.5 rounded-md border border-input bg-transparent px-3 py-1.5 text-sm shadow-sm transition-colors focus-within:ring-1 focus-within:ring-ring"
      onClick={() => inputRef.current?.focus()}
      onKeyDown={(event) => {
        if (event.currentTarget === event.target && (event.key === "Enter" || event.key === " ")) {
          event.preventDefault();
          inputRef.current?.focus();
        }
      }}
    >
      {value.map((branch) => (
        <Badge
          key={branch}
          variant="secondary"
          className="gap-1 pr-1 font-mono text-xs"
        >
          {branch}
          {!disabled && (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                removeBranch(branch);
              }}
              className="rounded-full hover:bg-muted-foreground/20 p-0.5"
            >
              <X className="size-2.5" />
              <span className="sr-only">Remove {branch}</span>
            </button>
          )}
        </Badge>
      ))}
      <input
        ref={inputRef}
        value={inputValue}
        onChange={(e) => setInputValue(e.target.value)}
        onKeyDown={handleKeyDown}
        onBlur={handleBlur}
        placeholder={value.length === 0 ? placeholder : ""}
        disabled={disabled}
        className="min-w-[120px] flex-1 bg-transparent outline-none placeholder:text-muted-foreground text-sm font-mono"
      />
    </div>
  );
}

// ---------------------------------------------------------------------------
// CodebaseSheet
// ---------------------------------------------------------------------------

type CodebaseSheetProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  mode: "create" | "edit";
  target: CodeRepositoryView | null;
  onSuccess: (item: CodeRepositoryView) => void;
};

export function CodebaseSheet({
  open,
  onOpenChange,
  mode,
  target,
  onSuccess,
}: CodebaseSheetProps) {
  const t = useTranslations("adminCodebase");
  const tCommon = useTranslations("common.actions");
  const resolveErrorMessage = useLocalizedErrorMessage();

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [remoteURL, setRemoteURL] = useState("");
  const [sshKey, setSshKey] = useState("");
  const [defaultBranch, setDefaultBranch] = useState("");
  const [allowedBranches, setAllowedBranches] = useState<string[]>([]);
  const [pending, setPending] = useState(false);
  const [preflightPending, setPreflightPending] = useState(false);
  const [preflightResult, setPreflightResult] = useState<PreflightCodeRepositoryResult | null>(null);

  useEffect(() => {
    if (open) {
      if (mode === "edit" && target) {
        setName(target.name);
        setDescription(target.description ?? "");
        setRemoteURL(target.remoteURL);
        setSshKey("");
        setDefaultBranch(target.defaultBranch ?? "");
        setAllowedBranches(target.allowedBranches ?? []);
      } else {
        setName("");
        setDescription("");
        setRemoteURL("");
        setSshKey("");
        setDefaultBranch("");
        setAllowedBranches([]);
      }
      setPreflightResult(null);
    }
  }, [open, mode, target]);

  useEffect(() => {
    setPreflightResult(null);
  }, [remoteURL, sshKey, defaultBranch, allowedBranches]);

  async function handlePreflight() {
    if (mode !== "create" || !remoteURL.trim() || preflightPending) return;
    setPreflightPending(true);
    try {
      const token = await resolveAccessToken();
      const result = await preflightCodeRepository(token, {
        remote_url: remoteURL.trim(),
        ssh_private_key: sshKey.trim() || undefined,
        default_branch: defaultBranch.trim() || undefined,
        allowed_branches: allowedBranches.length > 0 ? allowedBranches : undefined,
      });
      setPreflightResult(result);
      if (result.success) {
        toast.success(t("toast.preflightPassed"));
      } else {
        toast.error(t("toast.preflightFailed"), {
          description: result.errorMessage || result.errorCode,
        });
      }
    } catch (error) {
      toast.error(t("toast.preflightFailed"), { description: resolveErrorMessage(error) });
    } finally {
      setPreflightPending(false);
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!name.trim() || (mode === "create" && !remoteURL.trim())) return;
    setPending(true);
    try {
      const token = await resolveAccessToken();
      let result: CodeRepositoryView;
      if (mode === "create") {
        const payload: CreateCodeRepositoryRequest = {
          name: name.trim(),
          description: description.trim() || undefined,
          remote_url: remoteURL.trim(),
          ssh_private_key: sshKey.trim() || undefined,
          default_branch: defaultBranch.trim() || undefined,
          allowed_branches: allowedBranches.length > 0 ? allowedBranches : undefined,
        };
        result = await createCodeRepository(token, payload);
        toast.success(t("toast.created"));
      } else {
        const payload: UpdateCodeRepositoryRequest = {
          name: name.trim(),
          description: description.trim() || undefined,
          default_branch: defaultBranch.trim() || undefined,
          allowed_branches: allowedBranches,
        };
        result = await updateCodeRepository(token, target!.id, payload);
        toast.success(t("toast.updated"));
      }
      onSuccess(result);
      onOpenChange(false);
    } catch (error) {
      toast.error(
        mode === "create" ? t("toast.createFailed") : t("toast.updateFailed"),
        { description: resolveErrorMessage(error) },
      );
    } finally {
      setPending(false);
    }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-[480px] sm:max-w-[480px] overflow-y-auto">
        <SheetHeader>
          <SheetTitle>
            {mode === "create" ? t("sheet.createTitle") : t("sheet.editTitle")}
          </SheetTitle>
        </SheetHeader>

        <form onSubmit={(e) => void handleSubmit(e)} className="mt-6 space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="repo-name">{t("fields.name")}</Label>
            <Input
              id="repo-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("sheet.namePlaceholder")}
              required
              disabled={pending}
            />
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="repo-description">{t("fields.description")}</Label>
            <Input
              id="repo-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder={t("sheet.descriptionPlaceholder")}
              disabled={pending}
            />
          </div>

          {mode === "create" ? (
            <div className="space-y-1.5">
              <Label htmlFor="repo-url">{t("fields.remoteURL")}</Label>
              <Input
                id="repo-url"
                value={remoteURL}
                onChange={(e) => setRemoteURL(e.target.value)}
                placeholder={t("sheet.remoteURLPlaceholder")}
                required
                disabled={pending}
              />
            </div>
          ) : null}

          <div className="space-y-1.5">
            <Label htmlFor="repo-branch">{t("fields.defaultBranch")}</Label>
            <Input
              id="repo-branch"
              value={defaultBranch}
              onChange={(e) => setDefaultBranch(e.target.value)}
              placeholder={t("sheet.defaultBranchPlaceholder")}
              disabled={pending}
            />
          </div>

          <div className="space-y-1.5">
            <Label>{t("fields.allowedBranches")}</Label>
            <BranchTagInput
              value={allowedBranches}
              onChange={setAllowedBranches}
              placeholder={t("sheet.allowedBranchesPlaceholder")}
              disabled={pending}
            />
            <p className="text-xs text-muted-foreground">
              {allowedBranches.length === 0
                ? t("sheet.allowedBranchesEmpty")
                : t("sheet.allowedBranchesHint")}
            </p>
          </div>

          {mode === "create" ? (
            <div className="space-y-1.5">
              <Label htmlFor="repo-ssh">{t("fields.sshKey")}</Label>
              <Textarea
                id="repo-ssh"
                value={sshKey}
                onChange={(e) => setSshKey(e.target.value)}
                placeholder={t("sheet.sshKeyPlaceholder")}
                className="font-mono text-xs"
                rows={6}
                disabled={pending}
              />
              <p className="text-xs text-muted-foreground">{t("sheet.sshKeyHint")}</p>
            </div>
          ) : null}

          {mode === "create" ? (
            <div className="space-y-2 rounded-md border border-border/60 bg-muted/20 p-3">
              <div className="flex items-center justify-between gap-3">
                <div className="min-w-0 text-xs text-muted-foreground">
                  {t("preflight.description")}
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="h-7 shrink-0 text-xs"
                  disabled={pending || preflightPending || !remoteURL.trim()}
                  onClick={() => void handlePreflight()}
                >
                  {preflightPending ? (
                    <SpinnerLabel>{t("preflight.testing")}</SpinnerLabel>
                  ) : (
                    t("preflight.action")
                  )}
                </Button>
              </div>
              {preflightResult ? (
                <div className="flex items-start gap-2 text-xs">
                  {preflightResult.success ? (
                    <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-emerald-600" />
                  ) : (
                    <XCircle className="mt-0.5 size-3.5 shrink-0 text-destructive" />
                  )}
                  <div className={preflightResult.success ? "text-muted-foreground" : "text-destructive"}>
                    <div className="font-medium">
                      {preflightResult.success ? t("preflight.success") : t("preflight.failed")}
                    </div>
                    {preflightResult.success ? (
                      <div className="mt-0.5">
                        {t("preflight.successDetail", {
                          branch: preflightResult.defaultBranch || "-",
                          count: preflightResult.branches.length,
                        })}
                        {preflightResult.branches.length > 0 ? (
                          <span className="ml-1 font-mono">
                            {preflightResult.branches.slice(0, 5).join(", ")}
                            {preflightResult.branches.length > 5 ? "…" : ""}
                          </span>
                        ) : null}
                      </div>
                    ) : (
                      <div className="mt-0.5">
                        {preflightResult.errorMessage || preflightResult.errorCode}
                      </div>
                    )}
                  </div>
                </div>
              ) : null}
            </div>
          ) : null}

          <SheetFooter className="pt-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={pending}
            >
              {tCommon("cancel")}
            </Button>
            <Button
              type="submit"
              disabled={
                pending ||
                !name.trim() ||
                (mode === "create" && !remoteURL.trim())
              }
            >
              {pending ? (
                <SpinnerLabel>
                  {mode === "create" ? t("sheet.creating") : t("sheet.saving")}
                </SpinnerLabel>
              ) : (
                tCommon("save")
              )}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}
