import styles from "../AppShell.module.css";

export function ListSkeleton() {
  return (
    <div className={styles.skeleton} aria-busy="true" aria-label="Loading">
      <div className={styles.skelLine} />
      <div className={styles.skelCard} />
      <div className={styles.skelCard} />
      <div className={styles.skelCard} />
    </div>
  );
}
