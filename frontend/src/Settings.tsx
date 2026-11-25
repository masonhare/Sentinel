import React, { useEffect, useRef } from "react";
import ServiceSettings from "./ServiceSettings";
import type { RuntimeConfig } from "./api/types";

export interface SettingsModalProps {
  runtime?: RuntimeConfig;
  error?: string;
  account?: { name: string; role: string; workspaceName?: string; collectionStatus?: string };
  isModal?: boolean;
  onClose?: () => void;
  children?: React.ReactNode;
}

export default function Settings({
  runtime,
  error = "",
  account,
  isModal = false,
  onClose,
  children,
}: SettingsModalProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const triggerRef = useRef<HTMLElement | null>(
    typeof document !== "undefined" && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null
  );

  useEffect(() => {
    if (!isModal) return;
    const dialog = dialogRef.current;
    const trigger = triggerRef.current;
    if (dialog && typeof dialog.showModal === "function") {
      try {
        dialog.showModal();
      } catch {
        dialog.setAttribute("open", "");
      }
    }
    const closeBtn = dialog?.querySelector<HTMLElement>("button.close, button[aria-label='Close settings']");
    closeBtn?.focus();

    return () => {
      if (dialog && typeof dialog.close === "function") {
        try {
          dialog.close();
        } catch {
          dialog.removeAttribute("open");
        }
      }
      trigger?.focus();
    };
  }, [isModal]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLDialogElement>) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onClose?.();
      return;
    }
    if (e.key === "Tab") {
      const dialog = dialogRef.current;
      if (!dialog) return;
      const focusable = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )
      );
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];

      if (e.shiftKey) {
        if (document.activeElement === first) {
          e.preventDefault();
          last.focus();
        }
      } else {
        if (document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    }
  };

  if (isModal) {
    return (
      <dialog
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-label="Settings"
        className="modal settings-modal"
        onKeyDown={handleKeyDown}
      >
        <div className="modal-header">
          <h2>Settings</h2>
          <button
            type="button"
            className="close"
            aria-label="Close settings"
            onClick={onClose}
          >
            ✕
          </button>
        </div>
        <div className="modal-body">
          {children || <ServiceSettings runtime={runtime} error={error} account={account} />}
        </div>
      </dialog>
    );
  }

  return children ? <>{children}</> : <ServiceSettings runtime={runtime} error={error} account={account} />;
}
