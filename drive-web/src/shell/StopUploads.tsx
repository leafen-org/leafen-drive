// Closing the uploads panel over what still goes up stops it all: that is
// asked first, and goes on meanwhile. Once nothing goes up any more there is
// nothing left to ask, and the question goes.
import { useEffect } from "react";
import { Dialog } from "../dialogs/Dialog";
import { clearUploads, useUploads } from "../files/uploads";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";

export function StopUploads() {
  const { closeDialog } = useDrive();
  const going = useUploads().some((item) => item.state === "running");
  useEffect(() => {
    if (!going) closeDialog();
  }, [going, closeDialog]);
  return (
    <Dialog
      wide="stop"
      title={
        <>
          <span data-dialog-name>{t("upload.stopTitle")}</span>
          <button className="icon-button small dialog-shut" aria-label={t("dialog.close")} onClick={closeDialog}>
            <Icon name="close" size={20} />
          </button>
        </>
      }
      actions={
        <>
          <button
            className="text-button"
            onClick={() => {
              closeDialog();
              clearUploads();
            }}
          >
            {t("upload.cancel")}
          </button>
          <button className="pill-button primary" onClick={closeDialog}>
            {t("upload.goOn")}
          </button>
        </>
      }
    >
      <p className="dialog-text">{t("upload.stopBody")}</p>
    </Dialog>
  );
}
