import { BrandMark } from "@/components/BrandMark";
import styles from "../AppShell.module.css";

type Props = {
  title: string;
  body: string;
  actionLabel: string;
  onAction: () => void;
};

export function EmptyState({ title, body, actionLabel, onAction }: Props) {
  return (
    <div className={styles.empty}>
      <BrandMark size={40} className={styles.emptyMark} />
      <strong>{title}</strong>
      <p>{body}</p>
      <button type="button" className={styles.primaryBtn} onClick={onAction}>
        {actionLabel}
      </button>
    </div>
  );
}
