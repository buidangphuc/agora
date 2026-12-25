## REMOVED Requirements

### Requirement: Scheduled logical backup of every service database

**Reason**: The backup job ran only in the deleted `marketplace` stack. The databases of `dev` and of the previews can be reset, and there is no production.

**Migration**: None. An environment whose data must survive needs its own backup before it goes live.

### Requirement: Backup retention prunes old dumps

**Reason**: The backup job ran only in the deleted `marketplace` stack. The databases of `dev` and of the previews can be reset, and there is no production.

**Migration**: None. An environment whose data must survive needs its own backup before it goes live.

### Requirement: Backup target bucket is provisioned via GitOps

**Reason**: The backup job ran only in the deleted `marketplace` stack. The databases of `dev` and of the previews can be reset, and there is no production.

**Migration**: None. An environment whose data must survive needs its own backup before it goes live.
