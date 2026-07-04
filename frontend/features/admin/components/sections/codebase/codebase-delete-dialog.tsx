"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import { deleteCodeRepository } from "@/features/admin/api";
import type { CodeRepositoryView } from "@/features/admin/api/codebase.types";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { SpinnerLabel } from "@/components/ui/spinner";

type DeleteCodebaseDialogProps = {
  repository: CodeRepositoryView | null;
  onClose: () => void;
  onDeleted: (id: string) => void;
};

export function DeleteCodebaseDialog({
  repository,
  onClose,
  onDeleted,
}: DeleteCodebaseDialogProps) {
  const t = useTranslations("adminCodebase");
  const tCommon = useTranslations("common.actions");
  const resolveErrorMessage = useLocalizedErrorMessage();
  const [pending, setPending] = useState(false);

  async function handleConfirm() {
    if (!repository) return;
    setPending(true);
    try {
      const token = await resolveAccessToken();
      await deleteCodeRepository(token, repository.id);
      onDeleted(repository.id);
      toast.success(t("toast.deleted"));
      onClose();
    } catch (error) {
      toast.error(t("toast.deleteFailed"), { description: resolveErrorMessage(error) });
    } finally {
      setPending(false);
    }
  }

  return (
    <AlertDialog open={repository !== null} onOpenChange={(open) => !open && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("deleteDialog.title")}</AlertDialogTitle>
          <AlertDialogDescription>
            {t("deleteDialog.description", { name: repository?.name ?? "" })}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending} onClick={onClose}>
            {tCommon("cancel")}
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={pending}
            onClick={(e) => {
              e.preventDefault();
              void handleConfirm();
            }}
          >
            {pending ? (
              <SpinnerLabel>{t("deleteDialog.deleting")}</SpinnerLabel>
            ) : (
              tCommon("delete")
            )}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
