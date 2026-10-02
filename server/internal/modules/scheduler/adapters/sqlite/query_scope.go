package sqlite

// Queues predating platform lifecycle support have no explicit lifecycle column.
// Scope them by immutable creation time and, when available, their run binding.
// An ambiguous millisecond at a cancelled lifecycle boundary stays hidden.
const currentLifecycleJobSQL = `EXISTS(
 SELECT 1 FROM platform_account_lifecycles life
 JOIN platform_users current_user ON current_user.id=life.user_id
 WHERE life.user_id=q.owner_user_id AND life.lifecycle_no=current_user.account_lifecycle_no
 AND current_user.cancelled_at IS NULL AND life.ended_at IS NULL AND q.created_at>=life.started_at
 AND NOT EXISTS(SELECT 1 FROM platform_account_lifecycles prior
   WHERE prior.user_id=life.user_id AND prior.lifecycle_no<life.lifecycle_no AND prior.ended_at>=q.created_at)
 AND (NULLIF(q.run_id,'') IS NULL OR EXISTS(
   SELECT 1 FROM automation_runs run JOIN douyin_bindings binding ON binding.id=run.binding_id
   WHERE run.id=q.run_id AND binding.owner_user_id=life.user_id AND binding.owner_lifecycle_no=life.lifecycle_no
  ))
)`
