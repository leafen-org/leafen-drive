// How often a video was opened and when it was made, along the foot of its
// picture in the details. Who opened it isn't told here (Dashboard.tsx).
import type { DriveFile } from "../api";
import { dashboardApi } from "../dashboard/dashboardApi";
import { formatNumericDay } from "../format";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useOfFile } from "./ofFile";

export function VideoOpened({ file }: { file: DriveFile }) {
  const opens = useOfFile(file.id, dashboardApi.read).now?.videoOpens;
  if (!opens) return null;
  const said = opens.times ? t("details.videoOpened", { count: opens.times }) : t("details.videoOpenedFewer", { count: opens.fewerThan ?? 0 });
  return <p className="details-opened"><Icon name="play" size={18} /><bdi>{said}</bdi> • <bdi>{formatNumericDay(file.createdTime)}</bdi></p>;
}
