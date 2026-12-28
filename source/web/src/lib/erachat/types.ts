// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
/** What everyone may see of a user. avatar_id: a media id. banner_id: another, over banner_color ('' = the default). bio_css: unfiltered, show it only through safeStyle. */
export interface Profile { id: string; username: string; display_name: string; bio: string; avatar_id: string | null; banner_color: string; banner_id: string | null; bio_css: string; links: string[]; status_text: string; created_at: string }
export interface User extends Profile { email?: string; email_verified?: boolean; notify_level?: 'all' | 'mentions' | 'none' } // notify_level: which messages give a notice; mentions: also private chats
/** What a user chose. Others never get to see 'invisible': that person is offline to them. */
export type Mode = 'online' | 'idle' | 'dnd' | 'invisible';
export interface Peer { id: string; username: string; display_name: string; online: boolean; status?: Mode; last_seen: string | null }
export interface Conversation {
  id: string; type: 'direct' | 'group'; title?: string; member_count: number; peer?: Peer;
  parent_id?: string; // a thread or channel of that conversation, with the same type and members
  is_channel?: boolean; channel_type?: 'text' | 'voice' | 'stage'; category_id?: string; position?: number; // channels: lower comes first
  room_approval?: boolean; // a voice or stage channel: members enter its room only once the owner or an admin let them in
  is_private?: boolean; // a channel and its threads: not everyone in the community may see it
  may?: Rights; // what I may do in it, see Chat.may
  history_seq?: number; // I may not read messages up to this one; none = I may read all
  channel_id?: string; // a thread: the channel it was made in; none = the main chat
  muted?: boolean; // by me, see Chat.muted
  blocked_by_me?: boolean; // private chats: I blocked the other side
  wallpaper_id?: string; // a media id: my own background for it; none = the default
  categories?: { id: string; title: string }[]; // of a community, in the order to show them
  description?: string; avatar_id?: string; banner_id?: string; // the page of a community; the pictures are media ids
  is_public?: boolean; join_requests?: number; // of a community: its link lets people in at once; how many wait to be let in (owner and admins only)
  folder?: string; // my own folder for the community
  created_by?: string; my_role?: Member['role']; // my_role: in a thread or channel always 'member', ask the parent
  personal?: boolean; member_names?: string[]; member_ids?: string[]; // a group grown out of a private chat, and its other members
  e2ee: boolean; e2ee_session: number; pinned_at: string | null; archived_at?: string | null; last_seq: number; unread: number; updated_at: string; my_last_read_seq: number;
  peer_last_delivered_seq: number; peer_last_read_seq: number; last_message?: Preview | null;
  disappear_days?: number; disappear_by?: string; // new messages vanish after so many days (0 = they stay); who chose that last
  hangout_seconds?: number; // time two or more members spent in the hangout room
}
/** moderate: delete the messages of others. */
export interface Rights { send: boolean; create_threads: boolean; attach: boolean; react: boolean; pin: boolean; moderate: boolean }
/** A deleted group, channel or thread that I may restore. */
export interface TrashItem { id: string; title: string; parent_id?: string; parent_title?: string; is_channel: boolean; channel_type?: Conversation['channel_type']; personal: boolean; deleted_at: string; purge_at: string }
/** Short form of a message: the last one in the chat list, or the one quoted by a reply. */
export interface Preview { id: string; sender_id: string; sender_name: string; type?: string; content: string; mime_type?: string; expires_at?: string }
export interface Message {
  id: string; conversation_id: string; seq: number; sender_id: string; client_message_id: string;
  content: string; created_at: string; type?: string; // "e2ee": content is ciphertext; "deleted": placeholder without content
  expires_at?: string; // gone for everyone from then on
  edited_at?: string;
  previous_content?: string; // the text before the last edit ("" = there was no caption)
  pinned_at?: string; // pinned for everyone in the conversation
  media?: { id: string; mime_type: string; size_bytes: number; filename: string };
  reactions?: { user_id: string; emoji: string }[];
  reply_to?: Preview;
  pending?: boolean; failed?: boolean; // client-only
}
/** A finished call, shown between the messages of its conversation. group: a stay in the hangout room. */
export interface LogCall {
  id: string; caller_id: string; call_type: 'voice' | 'video'; status: 'ended' | 'rejected' | 'cancelled' | 'missed' | 'failed';
  ended_at: string; duration_seconds: number; people: number; group: boolean;
}
export type SharedKind = 'media' | 'docs' | 'links';
export interface Member { user_id: string; username: string; display_name: string; role: 'owner' | 'admin' | 'member'; online?: boolean; status?: Mode }
/** What the link of a community shows. status: mine. */
export interface Invite { id: string; title: string; description: string; avatar_id?: string; banner_id?: string; member_count: number; is_public: boolean; status: 'member' | 'pending' | 'none' }
export interface UserRef { id: string; username: string; display_name: string }
