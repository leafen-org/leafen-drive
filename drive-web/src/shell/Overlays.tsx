// The notices over the page's foot, with their actions.
import { useRef } from "react";
import { BoxFaultSaid } from "@leafen/shared-web/boxFault";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { useWindowFoot } from "./noticePlace";

export function Toasts() {
  const { toasts, dismiss, runToast } = useDrive();
  // What a share window told stands on its middle while it is open, 4 past its lower edge. Once at the page's foot it stays there: the next
  // window opened would seem to have told it.
  const foot = useWindowFoot();
  const landed = useRef<number | undefined>(undefined);
  if (!foot && toasts.length) landed.current = toasts[0].id;
  const at = foot && toasts.some((toast) => toast.inWindow && toast.id !== landed.current) ? { left: foot.middle, top: foot.bottom + 4 } : null;
  // Read out over what is being read, so the words read are not cut off.
  return (
    <div className={`toasts${at ? " at-window" : ""}`} style={at ?? undefined} role="status" aria-live="assertive">
      {toasts.map((toast) => (
        <div key={toast.id} className="toast">
          <span className="grow">{toast.text}</span>
          {toast.actions?.map((action) => (
            <button
              key={action.label}
              className="toast-action"
              onClick={() => runToast(toast, action)}
            >
              {action.label}
            </button>
          ))}
          <button className="icon-button small on-dark" aria-label={t("toast.dismiss")} onClick={() => dismiss(toast.id)}>
            <Icon name="close" size={16} />
          </button>
        </div>
      ))}
      <BoxFaultSaid part="Drive" className="toast" />
    </div>
  );
}
