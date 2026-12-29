Image: postgres@sha256:8c56a5f8982cf54400049fdfa1887ac6c3894f9a3c2e1c96646a69a7b9751084
PostgreSQL 16.16 (Debian 16.16-1.pgdg13+1) on x86_64-pc-linux-gnu, compiled by gcc (Debian 14.2.0-19) 14.2.0, 64-bit
Statements of data-model.md: SHA-256 2ac8038e85e44502eb9839bc3be8f39027efb37606be7669f38d19932e2289c8
Statements of data-model-later.md: SHA-256 3bf76182c70ebf80d9e999e15a8ef65289e8a9043c9bedcb7e7f04fc6983d59a
stubs.sql: SHA-256 5f0448a9ceeef28249281bb60fdfdc2b5a865a5aacbb44a78335aafeae4ffa76
seed.sql: SHA-256 2dee77e56e173df053a731e0e53814104d4d5fd8eef16869466d833cfcb6d9ae
cases.sql: SHA-256 9e9a5476e5776eae2ac5ab02aa7f48986c65fd1678bf0082067b830cb9f4c302
sessions.sql: SHA-256 74e88931481f45a5b2cd9cac6e86f5f5a9b347cd3afe9b47919d77f09b5d83f7

| Part | Case | Expected | Got | |
| --- | --- | --- | --- | --- |
| Phase 1 | storage in a recorded bucket of its own organization | accepted | accepted | same |
| Phase 1 | storage in a bucket of another organization | refused: storages_bucket_owner_id_organization_id_provider_fkey | refused: storages_bucket_owner_id_organization_id_provider_fkey | same |
| Phase 1 | storage in a PBS bucket | refused: storages_bucket_owner_id_organization_id_provider_fkey | refused: storages_bucket_owner_id_organization_id_provider_fkey | same |
| Phase 1 | storage in a bucket nobody recorded | refused: storages_bucket_owner_id_organization_id_provider_fkey | refused: storages_bucket_owner_id_organization_id_provider_fkey | same |
| Phase 1 | second storage in the same bucket | refused: storages_bucket_key | refused: storages_bucket_key | same |
| Phase 1 | prefix that would also open its neighbour | refused: storages_prefix | refused: storages_prefix | same |
| Phase 1 | storage that is not S3 | refused: storages_kind | refused: storages_kind | same |
| Phase 1 | storage moved to another bucket | refused: storages keeps its history | refused: storages keeps its history | same |
| Phase 1 | storage given to another organization | refused: storages keeps its history | refused: storages keeps its history | same |
| Phase 1 | removed storage taken back | refused: storages keeps its history | refused: storages keeps its history | same |
| Phase 1 | storage deleted | refused: storages keeps its history | refused: storages keeps its history | same |
| Phase 1 | bucket given to another organization | refused: bucket_owners keeps its history | refused: bucket_owners keeps its history | same |
| Phase 1 | bucket given to PBS | refused: bucket_owners keeps its history | refused: bucket_owners keeps its history | same |
| Phase 1 | record deleted after its storage was removed | refused: storages_bucket_owner_id_organization_id_provider_fkey | refused: storages_bucket_owner_id_organization_id_provider_fkey | same |
| Phase 1 | record with a typing mistake deleted, no storage used it | accepted | accepted | same |
| Phase 1 | bucket without an owner | refused: bucket_owners_one_owner | refused: bucket_owners_one_owner | same |
| Phase 1 | credential of a storage opened by its organization | sealed | sealed | same |
| Phase 1 | the same by another organization | NULL | NULL | same |
| Phase 1 | the same after PBS was found in the bucket | NULL | NULL | same |
| Phase 1 | the same after the storage was removed | NULL | NULL | same |
| Phase 1 | the same after the credential failed | NULL | NULL | same |
| Phase 1 | the same after its end | NULL | NULL | same |
| Phase 1 | storage at an address nobody recorded | refused: storages_address_provider_fkey | refused: storages_address_provider_fkey | same |
| Phase 1 | storage at an address of another provider | refused: storages_address_provider_fkey | refused: storages_address_provider_fkey | same |
| Phase 1 | second owner for one bucket | refused: bucket_owners_bucket_key | refused: bucket_owners_bucket_key | same |
| B1 | direct access to a storage where overwriting has no answer | refused: storages_direct | refused: storages_direct | same |
| B1 | direct access where the end of a credential was never tested | refused: storages_direct | refused: storages_direct | same |
| Phase 1 | reader that can delete | refused: storage_credentials_bounds | refused: storage_credentials_bounds | same |
| Phase 1 | maintenance that can delete versions | refused: storage_credentials_bounds | refused: storage_credentials_bounds | same |
| Phase 1 | second current reader of one storage | refused: storage_credentials_current_key | refused: storage_credentials_current_key | same |
| Phase 1 | reader whose deletion test was never run | refused: storage_credentials_bounds | refused: storage_credentials_bounds | same |
| B1 | writers for two machines in one bucket | accepted | accepted | same |
| B1 | writer for a machine of another organization | refused: writer_accesses_agent_id_organization_id_fkey | refused: writer_accesses_agent_id_organization_id_fkey | same |
| B1 | second machine in a repository that is not shared | refused: writer_accesses_one_machine | refused: writer_accesses_one_machine | same |
| B1 | calling the writer shared does not make the repository shared | refused: writer_accesses_repository_id_organization_id_shared_fkey | refused: writer_accesses_repository_id_organization_id_shared_fkey | same |
| B1 | shared repository without a name under the decision | refused: repositories_shared | refused: repositories_shared | same |
| B1 | writer in use before the foreign prefix was refused | refused: writer_accesses_bounded | refused: writer_accesses_bounded | same |
| B1 | writer that lives longer than 14 days | refused: writer_accesses_life | refused: writer_accesses_life | same |
| B1 | direct writer on a storage that only has the gateway | refused: this storage gives no such access | refused: this storage gives no such access | same |
| B1 | new writer while PBS uses the bucket | refused: this storage gives no such access | refused: this storage gives no such access | same |
| B1 | job of a worker while PBS uses the bucket | 0 | 0 | same |
| B1 | writer called ended while its end is unproven | refused: writer_accesses_ended | refused: writer_accesses_ended | same |
| B1 | that machine is listed as residual access | 1 | 1 | same |
| B1 | writer moved to another prefix | refused: an access keeps its place | refused: an access keeps its place | same |
| B1 | writer issued for the account before the last change | refused: this storage gives no such access | refused: this storage gives no such access | same |
| B1 | shared PBS without the statement about its buckets | refused: integration_servers_shared | refused: integration_servers_shared | same |
| B2 | worker of organization b asks: job of a in the same zone | 0 | 0 | same |
| B2 | worker of organization a asks | 1 | 1 | same |
| B2 | shared worker asks, organization has not allowed the pool | 0 | 0 | same |
| B2 | shared worker asks, organization allows the pool | 1 | 1 | same |
| B2 | worker in another zone | 0 | 0 | same |
| B2 | worker without this ability | 0 | 0 | same |
| B2 | worker whose isolation is not tested | 0 | 0 | same |
| B2 | an agent asks for a check | 0 | 0 | same |
| B2 | backup of machine 1, machine 1 asks | 1 | 1 | same |
| B2 | backup of machine 1, machine 2 asks | 0 | 0 | same |
| B2 | backup of machine 1 without a current writer | 0 | 0 | same |
| B2 | backup of machine 1 after it was revoked | 0 | 0 | same |
| B2 | attempt by another agent than the job names | refused: job_attempts_assigned_agent | refused: job_attempts_assigned_agent | same |
| B2 | attempt by a worker of another organization | refused: job_attempts_own_worker | refused: job_attempts_own_worker | same |
| B2 | attempt by a shared worker that the organization never allowed | refused: job_attempts_shared_worker | refused: job_attempts_shared_worker | same |
| B2 | restore test given to an agent | refused: jobs_agent_kinds | refused: jobs_agent_kinds | same |
| B2 | job without a runner | refused: jobs_runner | refused: jobs_runner | same |
| B2 | check with the maintenance identity | refused: jobs_identity | refused: jobs_identity | same |
| B2 | restore test with the maintenance identity | refused: jobs_identity | refused: jobs_identity | same |
| B2 | job for a recovery point in another repository | refused: jobs_recovery_point | refused: jobs_recovery_point | same |
| B2 | check that points to a backup job | refused: checks_worker_attempt | refused: checks_worker_attempt | same |
| B2 | check that points to an inventory job | refused: checks_worker_attempt | refused: checks_worker_attempt | same |
| B2 | check that points to a lost attempt | refused: checks_worker_attempt | refused: checks_worker_attempt | same |
| B2 | check that points to an attempt in another repository | refused: checks_worker_attempt | refused: checks_worker_attempt | same |
| B2 | full check that read 9 of 10 packs | refused: checks_all_data | refused: checks_all_data | same |
| B2 | full check without a number of packs | refused: checks_all_data | refused: checks_all_data | same |
| B2 | restore test with 4 of 5 items equal | refused: checks_all_equal | refused: checks_all_equal | same |
| B2 | restore test recorded for another point than the job named | refused: checks_ordered_point | refused: checks_ordered_point | same |
| B2 | check older than its recovery point | refused: check_subjects_existed | refused: check_subjects_existed | same |
| B2 | changing a passed check | refused: checks keeps its history | refused: checks keeps its history | same |
| B2 | changing an ended attempt | refused: job_attempts keeps its history | refused: job_attempts keeps its history | same |
| B2 | result of the first worker after the job went to a second one | refused: job_attempts keeps its history | refused: job_attempts keeps its history | same |
| B2 | present, confirmed by nobody | refused: recovery_points_confirmed | refused: recovery_points_confirmed | same |
| B2 | present, confirmed by a check instead of an inventory | refused: recovery_points_confirming_worker | refused: recovery_points_confirming_worker | same |
| B2 | all data read after the point was made | created verified | created verified | same |
| B2 | point made after the check | created | created | same |
| B2 | only a sample was read | created | created | same |
| B2 | a structure check fails later | created | created | same |
| B2 | another PBS snapshot fails | created verified | created verified | same |
| B2 | partial backup, all data read | created partial verified | created partial verified | same |
| B2 | restore test passes, then one fails | created verified tested, then created verified | created verified tested, then created verified | same |
| B2 | restore test passed, then a structure check fails | created | created | same |
| B2 | verified and tested, then a prune | created | created | same |
| B2 | then all data was read again | created verified | created verified | same |
| B2 | then it was also compared again | created verified tested | created verified tested | same |
| B3 | retention removes the older of two good copies | accepted | accepted | same |
| B3 | one plan removes every copy of a machine | refused: removal refused: present, successful, verified | refused: removal refused: present, successful, verified | same |
| B3 | the batch leaves none, each removal alone would | refused: removal refused: present, successful, verified | refused: removal refused: present, successful, verified | same |
| B3 | two plans in two repositories together go below the minimum of 2 | refused: removal refused: present, successful, verified | refused: removal refused: present, successful, verified | same |
| B3 | the newest copy, an older good one stays | refused: removal refused: present, successful, verified | refused: removal refused: present, successful, verified | same |
| B3 | the only copy that passed a restore test | refused: removal refused: tested | refused: removal refused: tested | same |
| B3 | the only verified copy, a newer one is unverified | refused: removal refused: verified | refused: removal refused: verified | same |
| B3 | only partial copies would stay | refused: removal refused: successful, verified | refused: removal refused: successful, verified | same |
| B3 | recovery point with a hold | refused: removal refused: hold | refused: removal refused: hold | same |
| B3 | open anomaly of the machine | refused: removal refused: anomaly | refused: removal refused: anomaly | same |
| B3 | last copy, given up without an approval | refused: removal_plans_give_up | refused: removal_plans_give_up | same |
| B3 | last copy, given up with an approval | accepted | accepted | same |
| B3 | last copy with a hold, given up with an approval | refused: removal refused: hold | refused: removal refused: hold | same |
| B3 | item with another time of receipt | refused: removal_items_point | refused: removal_items_point | same |
| B3 | same recovery point in two open plans | refused: removal_plans_open_key | refused: removal_plans_open_key | same |
| B3 | start while the writers were not ended | refused: removal_plans_start | refused: removal_plans_start | same |
| B3 | start without a tested fallback | refused: removal_plans_start | refused: removal_plans_start | same |
| B3 | forget, everything in order | 1 | 1 | same |
| B3 | the instructions name exactly the locked items | true | true | same |
| B3 | forget without the place of the plan | 0 | 0 | same |
| B3 | the policy changed after the plan: the job fails | failed | failed | same |
| B3 | second forget in the same plan | refused: jobs_step_once_key | refused: jobs_step_once_key | same |
| B3 | forget with this restic version untested | 0 | 0 | same |
| B3 | forget while a writer is not ended | 0 | 0 | same |
| B3 | hold after the plan, before the start: the job fails | failed | failed | same |
| B3 | hold after the start | refused: the removal has already begun | refused: the removal has already begun | same |
| B3 | the other good copy fails a check after the plan: the job fails | failed | failed | same |
| B3 | prune before forget has ended: the job fails | failed | failed | same |
| B3 | lease ended, result unknown: a check of the same repository | 0 | 0 | same |
| B3 | the same job put back into the queue | 0 | 0 | same |
| B3 | release because the lease ended | refused: reservations_released | refused: reservations_released | same |
| B3 | release because the storage refused the credential | refused: reservations_stopped | refused: reservations_stopped | same |
| B3 | release after the process is gone and the repository was looked at | accepted | accepted | same |
| B3 | place of a plan released while the plan is open | refused: the plan has not ended | refused: the plan has not ended | same |
| B3 | other check while the plan is open and no step runs | 0 | 0 | same |
| B3 | the check that belongs to the plan | 1 | 1 | same |
| B3 | next step after the worker of the last one was lost | 0 | 0 | same |
| B3 | plan closed after forget, without prune and full check | refused: removal_plans_end | refused: removal_plans_end | same |
| B3 | plan closed after prune, new inventory and full check | accepted | accepted | same |
| B3 | the same while the new inventory is not published | refused: the inventory is not published | refused: the inventory is not published | same |
| B3 | prune recorded before forget | refused: removal_plans_order | refused: removal_plans_order | same |
| B3 | the same with a sample | refused: removal_plans_full_check | refused: removal_plans_full_check | same |
| B3 | the same with a full check that failed | refused: removal_plans_full_check | refused: removal_plans_full_check | same |
| B3 | the same with a full check from before the prune | refused: removal_plans_end | refused: removal_plans_end | same |
| B3 | item added to a plan that has started | refused: the removal has already begun | refused: the removal has already begun | same |
| B3 | item taken out of a plan | refused: a removal never changes | refused: a removal never changes | same |
| B3 | recovery point called removed without a plan | refused: recovery_points_removed | refused: recovery_points_removed | same |
| B3 | recovery point called removed by a plan that does not name it | refused: recovery_points_removal | refused: recovery_points_removal | same |
| B3 | machine given up, the job does not carry the approval: the job fails | failed | failed | same |
| B3 | the same with the approval | running | running | same |
| B3 | the same, one more item after the approval: the job fails | failed | failed | same |
| B3 | started plan closed as stopped | refused: removal_plans_end | refused: removal_plans_end | same |
| B3 | two checks of one repository at a time | 1 | 1 | same |
| B3 | plan takes its place while a check is running | refused: reservations_no_mix | refused: reservations_no_mix | same |
| B3 | second restore to the same target | 0 | 0 | same |
| B3 | forget that is not part of a plan | refused: jobs_removal | refused: jobs_removal | same |
| B3 | deletion job with two tries | refused: jobs_one_try | refused: jobs_one_try | same |
| B4 | kit accepted, nothing restored | 0 of 2 not proven | 0 of 2 not proven | same |
| B4 | only the first repository was restored | 1 of 2 not proven | 1 of 2 not proven | same |
| B4 | the first is retired, the second was never tried | 1 of 2 not proven | 1 of 2 not proven | same |
| B4 | the second was restored without its source key | 1 of 2 not proven | 1 of 2 not proven | same |
| B4 | both restored with everything they need | 2 of 2 proven | 2 of 2 proven | same |
| B4 | then a new storage account | 0 of 2 not proven | 0 of 2 not proven | same |
| B4 | then a new format of one repository | 1 of 2 not proven | 1 of 2 not proven | same |
| B4 | then its recovery key file was removed | 1 of 2 not proven | 1 of 2 not proven | same |
| B4 | locked storage, restored without the checkpoint | 0 of 2 not proven | 0 of 2 not proven | same |
| B4 | restore with the key file of another repository | refused: cold_restores_repository_id_key_file_recovery_kit_id_fkey | refused: cold_restores_repository_id_key_file_recovery_kit_id_fkey | same |
| B4 | changing the evidence | refused: cold_restores keeps its history | refused: cold_restores keeps its history | same |
| B4 | old generation while a key file still uses it | true | true | same |
| B4 | complete published inventory, every version locked | true | true | same |
| B4 | locks extended after the inventory | true | true | same |
| B4 | provider not on the list | false | false | same |
| B4 | point newer than the inventory | false | false | same |
| B4 | one row lost | false | false | same |
| B4 | one old pack missing at the storage | false | false | same |
| B4 | one pack in governance mode | false | false | same |
| B4 | one lock past its end | false | false | same |
| B4 | one lock never read | false | false | same |
| B4 | crash between repacking and the new inventory | false | false | same |
| B4 | new inventory listed, not yet published | false | false | same |
| B4 | published without a receipt that was read back | refused: inventory_generations_published | refused: inventory_generations_published | same |
| B4 | indexes name more packs than were listed | false | false | same |
| B4 | recovery key file not in the inventory | false | false | same |
| B4 | first seen version whose contents do not match its name | refused: repository_objects_contents | refused: repository_objects_contents | same |
| B4 | two current versions of one object | refused: repository_objects_current_key | refused: repository_objects_current_key | same |
| B5 | first repository before the custodian accepted | refused: repositories_recovery_kit_id_organization_id_kit_accepted_fkey | refused: repositories_recovery_kit_id_organization_id_kit_accepted_fkey | same |
| B5 | acceptance taken back | refused: recovery_kits keeps its history | refused: recovery_kits keeps its history | same |
| B5 | second bootstrap | refused: recovery_kits_bootstrap | refused: recovery_kits_bootstrap | same |
| B5 | second bootstrap that calls itself generation 1 | refused: recovery_kits_organization_id_generation_key | refused: recovery_kits_organization_id_generation_key | same |
| B5 | generation that skips one | refused: recovery_kits_in_order | refused: recovery_kits_in_order | same |
| B5 | second generation without an approval | refused: recovery_kits_approval | refused: recovery_kits_approval | same |
| B5 | message with free text instead of a code | refused: job_messages_code | refused: job_messages_code | same |
| B5 | agent confirmed without its fingerprint | refused: agents_active | refused: agents_active | same |
| B5 | installer confirms another key than the expected one | refused: agents_expected | refused: agents_expected | same |
| B5 | installer confirms the expected key | accepted | accepted | same |
| B5 | grant that lets contents out without an approval | refused: unattended_grants_approval | refused: unattended_grants_approval | same |
| B5 | grant for longer than 90 days | refused: unattended_grants_end | refused: unattended_grants_end | same |
| B5 | single-owner mode with a confirmed independent contact | accepted | accepted | same |
| B5 | single-owner mode with an unconfirmed contact | refused: approval_rules_proven_contact | refused: approval_rules_proven_contact | same |
| B5 | single-owner mode with the own address | refused: approval_rules_proven_contact | refused: approval_rules_proven_contact | same |
| B5 | single-owner mode with a channel for alerts | refused: approval_rules_proven_contact | refused: approval_rules_proven_contact | same |
| B5 | address of the contact edited while the mode is on | refused: approval_rules_proven_contact | refused: approval_rules_proven_contact | same |
| B5 | contact exchanged for another confirmed one | accepted | accepted | same |
| B5 | own request approved | refused: approvals_second_person | refused: approvals_second_person | same |
| B5 | approved by someone who is not on the list | refused: approvals_organization_id_decided_by_fkey | refused: approvals_organization_id_decided_by_fkey | same |
| B5 | approval used twice | true false | true false | same |
| B5 | approval used for another change | false | false | same |
| B5 | approver removed before the use | false | false | same |
| B5 | only one approver left at the use | false | false | same |
| B5 | account of the approver frozen before the use | false | false | same |
| B5 | approver reset before the use, waits again | false | false | same |
| B5 | rule changed between approval and use | false | false | same |
| B5 | rule edited instead of replaced | refused: approval_rules keeps its history | refused: approval_rules keeps its history | same |
| B5 | rule with a wait of one hour | refused: approval_rules_wait | refused: approval_rules_wait | same |
| B5 | single owner: 71 hours after the notice | false | false | same |
| B5 | single owner: 73 hours after the notice | true | true | same |
| B5 | single owner: 97 hours after the notice | false | false | same |
| B5 | single owner: the contact never accepted the notice | false | false | same |
| B5 | single owner: only another channel accepted it | false | false | same |
| B5 | single owner: cancelled during the wait | false | false | same |
| B5 | single owner: contact exchanged during the wait | false | false | same |
| B5 | planned change done in its window | accepted | accepted | same |
| B5 | planned change done after its window | refused: planned_changes_done | refused: planned_changes_done | same |
| B5 | planned change after less than 72 hours | refused: planned_changes_window | refused: planned_changes_window | same |
| B5 | planned change that nobody approved | refused: planned_changes_approved | refused: planned_changes_approved | same |
| B5 | download by an API key with its grant | running | running | same |
| B5 | the grant has one use less afterwards | 0 | 0 | same |
| B5 | the same after the grant was revoked: the job fails | failed | failed | same |
| B5 | the same with a grant for another source: the job fails | failed | failed | same |
| B5 | the same with a grant for restores: the job fails | failed | failed | same |
| B5 | download by an API key without a grant | refused: jobs_grant | refused: jobs_grant | same |
| B5 | new database on an existing server without a review | refused: restores_reviewed | refused: restores_reviewed | same |
| B5 | restore over existing data without the typed name | refused: restores_confirmed | refused: restores_confirmed | same |
| B6 | one token for everything, called administer | refused: integration_credentials_mode | refused: integration_credentials_mode | same |
| B6 | switch on before a person confirmed the rights of the user | refused: integration_credentials_enabled | refused: integration_credentials_enabled | same |
| B6 | garbage collection on a shared server | refused: integration_credentials_shared | refused: integration_credentials_shared | same |
| B6 | the same, called dedicated | refused: integration_credentials_integration_id_server_mode_fkey | refused: integration_credentials_integration_id_server_mode_fkey | same |
| B6 | dedicated server attached by another organization | refused: integrations_dedicated | refused: integrations_dedicated | same |
| B6 | known server under an address that belongs to another | refused: integrations_address | refused: integrations_address | same |
| B6 | shared PVE | refused: integration_servers_shared | refused: integration_servers_shared | same |
| B6 | root namespace of a shared server | refused: the root namespace of a shared server belongs to nobody | refused: the root namespace of a shared server belongs to nobody | same |
| B6 | namespace inside the one of another organization | refused: namespaces of two organizations overlap | refused: namespaces of two organizations overlap | same |
| B6 | namespace that only begins with the same letters | accepted | accepted | same |
| B6 | one snapshot chosen by a person, deletion tested for this version | 1 | 1 | same |
| B6 | the same after an upgrade to an unknown version | 0 | 0 | same |
| B6 | the same while the version is not known | 0 | 0 | same |
| B6 | the same with the switch off | 0 | 0 | same |
| B6 | two snapshots in one plan | refused: removal refused: batch | refused: removal refused: batch | same |
| B6 | other work at the same server under its second address | 0 | 0 | same |
| B6 | the same when nothing is being removed | 1 | 1 | same |
| Review 3 | P1: storage moved away from a bucket with a live writer | refused: storages keeps its history | refused: storages keeps its history | same |
| Review 3 | P1: that writer after the storage was removed: still listed | 1 | 1 | same |
| Review 3 | P2: restore test that ended before its attempt began | refused: a check lies inside its attempt | refused: a check lies inside its attempt | same |
| Review 3 | P2: restore test without the point in its list | created verified | created verified | same |
| Review 3 | P3: snapshot ID of a verified point changed | refused: recovery_points keeps its history | refused: recovery_points keeps its history | same |
| Review 3 | P4: untested forget with a spare integration mode | refused: jobs_fields | refused: jobs_fields | same |
| Review 3 | P4: forget that calls itself another operation | refused: jobs_operation | refused: jobs_operation | same |
| Review 3 | P5: writer issued during a removal | refused: this repository is closed for writers | refused: this repository is closed for writers | same |
| Review 3 | P6: untried repository moved to generation 2, the organization | 1 of 2 not proven | 1 of 2 not proven | same |
| Review 3 | P6: the subtotal of generation 1 | generation 1: 1 of 1 proven | generation 1: 1 of 1 proven | same |
| Review 3 | P7: another pack in place of a published one | false | false | same |
| Review 3 | P8: approval without a wait under a rule of 72 hours | refused: approvals_rule | refused: approvals_rule | same |
| Review 3 | P9: contents from a PBS whose version nobody tested | 0 | 0 | same |
| Review 3 | P9: the same with a passed test for this version | 1 | 1 | same |
| Review 3 | P10: retention in PBS | refused: removal_plans_integration | refused: removal_plans_integration | same |
| Review 3 | P11: the worker that made a backup verifies it | refused: the worker that made a backup does not verify it | refused: the worker that made a backup does not verify it | same |
| Review 3 | P11: another worker verifies it | accepted | accepted | same |
| Review 3 | P11: point that names a job of another organization | refused: recovery_points_made_by | refused: recovery_points_made_by | same |
| Review 3 | P12: forget without tries left | 0 | 0 | same |
| Review 3 | P13: repository moved to another storage | refused: repositories keeps its history | refused: repositories keeps its history | same |
| Review 3 | P14: second machine while the first can still write | refused: writer_accesses_one_machine | refused: writer_accesses_one_machine | same |
| Review 3 | P15: decision that is four days old | false | false | same |
| Review 3 | P16: download with a used-up grant for enrollment: the job fails | failed | failed | same |
| Other | agent in a project of another organization | refused: agents_project_id_organization_id_fkey | refused: agents_project_id_organization_id_fkey | same |
| Other | same run reported twice | refused: jobs_run_key | refused: jobs_run_key | same |
| Other | run of an agent that names no schedule | refused: jobs_ordered_by | refused: jobs_ordered_by | same |
| Other | run of an agent that names its schedule | accepted | accepted | same |
| Two sessions | two plans, two repositories, minimum of 2: the second one | waited, refused: removal refused: present, successful, verified | waited, refused: removal refused: present, successful, verified | same |
| Two sessions | hold while a plan for the same machine is being written | waited, placed | waited, placed | same |
| Two sessions | two servers ask at the same time: the second gets the other job | did not wait, other job | did not wait, other job | same |
| Two sessions | two changes of one repository at the same time | waited, refused: duplicate key value violates unique constraint "reservations_exclusive_key" | waited, refused: duplicate key value violates unique constraint "reservations_exclusive_key" | same |
| Two sessions | a change and a check of one repository at the same time | waited, refused: conflicting key value violates exclusion constraint "reservations_no_mix" | waited, refused: conflicting key value violates exclusion constraint "reservations_no_mix" | same |
| Two sessions | one approval used by two servers | waited, false | waited, false | same |
| Two sessions | Phase 1: one bucket recorded for two organizations at the same time | waited, refused: duplicate key value violates unique constraint "bucket_owners_bucket_key" | waited, refused: duplicate key value violates unique constraint "bucket_owners_bucket_key" | same |
| Two sessions | Phase 1: PBS found in a bucket while a credential is being opened | waited, set | waited, set | same |
| Two sessions | P17: PBS found in a bucket while a writer is being issued | waited, set | waited, set | same |
| Two sessions | P17: the other way round | waited, refused: this storage gives no such access | waited, refused: this storage gives no such access | same |
| Two sessions | P17: writer issued while a removal takes its place | waited, refused: this repository is closed for writers | waited, refused: this repository is closed for writers | same |
| Two sessions | the last use of a grant by two servers | waited, false | waited, false | same |

Cases: 280, differences: 0
