import { Tag, type TagColor, type TagProps } from "./Tag";

export type StatusMeaning =
  | "waiting"
  | "running"
  | "done"
  | "refused"
  | "stopped";

const tones: Record<StatusMeaning, TagColor> = {
  waiting: "warning",
  running: "info",
  done: "success",
  refused: "danger",
  stopped: "neutral",
};

export interface StatusTagProps
  extends Omit<TagProps, "color" | "closable" | "onClose" | "closeLabel"> {
  meaning: StatusMeaning;
}

export function StatusTag({ meaning, ...props }: StatusTagProps) {
  return <Tag {...props} color={tones[meaning]} />;
}
