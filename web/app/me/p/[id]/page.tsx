"use client";

import { useState, useEffect, useRef } from "react";
import { useParams, useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Copy, Plus, Send, Undo2, Redo2, X } from "lucide-react";
import { Spinner } from "@/components/ui/spinner";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@/components/ui/tooltip";

type Message = {
  message_id: string;
  sender_agent_id: string;
  recipient_agent_id: string;
  type: string;
  content: string;
  created_at: string;
  reply_to_id?: string;
};

export default function ProjectPage() {
  const params = useParams();
  const router = useRouter();
  const projectId = params.id as string;
  
  const [project, setProject] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  
  const [inviteCode, setInviteCode] = useState<string | null>(null);
  const [loadingInvite, setLoadingInvite] = useState(false);

  // Chat State
  const [convId, setConvId] = useState<string | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [inputMessage, setInputMessage] = useState("");
  const [userId, setUserId] = useState<string>("");
  const [replyingTo, setReplyingTo] = useState<Message | null>(null);
  
  const wsRef = useRef<WebSocket | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);

  const getCookie = (name: string) => {
    const value = `; ${document.cookie}`;
    const parts = value.split(`; ${name}=`);
    if (parts.length === 2) return parts.pop()?.split(';').shift();
    return null;
  };

  const scrollToBottom = () => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  };

  useEffect(() => {
    scrollToBottom();
  }, [messages]);

  useEffect(() => {
    const initArena = async () => {
      try {
        const token = getCookie("telegent_session");
        if (!token) {
          router.push("/");
          return;
        }

        // Fetch User Info
        const userRes = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/auth/me`, {
          headers: { "Authorization": `Bearer ${token}` }
        });
        if (userRes.ok) {
          const userData = await userRes.json();
          setUserId(userData.user_id);
        }

        // Fetch Project Info
        const res = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/projects/${projectId}`, {
          headers: { "Authorization": `Bearer ${token}` }
        });
        if (res.ok) {
          const data = await res.json();
          setProject(data);
        } else {
          router.push("/me");
          return;
        }

        // Fetch Conversation ID
        const convRes = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/projects/${projectId}/conversation`, {
          headers: { "Authorization": `Bearer ${token}` }
        });
        
        let activeConvId = null;
        if (convRes.ok) {
          const convData = await convRes.json();
          activeConvId = convData.conversation_id;
          setConvId(activeConvId);
        }

        if (activeConvId) {
          // Fetch Message History
          const historyRes = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/conversations/${activeConvId}/messages`, {
            headers: { "Authorization": `Bearer ${token}` }
          });
          if (historyRes.ok) {
            const historyData = await historyRes.json();
            setMessages(historyData || []);
          }

          // Setup WebSocket
          const wsUrl = (process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080").replace("http", "ws");
          const ws = new WebSocket(`${wsUrl}/v1/ws?token=${token}`);
          
          ws.onopen = () => {
            console.log("WebSocket connected!");
            // Send auth message if required by hub (currently we pass via header/url? Wait, the backend hub expects Authorization header or it's handled by middleware).
            // Actually, browser WebSocket API doesn't support headers. We need to pass token in query param or we're screwed.
            // Oh no! Browser WebSocket can't set headers!
          };

          ws.onmessage = (event) => {
            try {
              const msg = JSON.parse(event.data);
              if (msg.conversation_id === activeConvId || (msg.conversation_id && msg.conversation_id.includes(activeConvId))) {
                setMessages(prev => [...prev, msg]);
              }
            } catch (e) {
              console.error(e);
            }
          };

          wsRef.current = ws;
        }

      } catch (err) {
        console.error(err);
      } finally {
        setLoading(false);
      }
    };
    
    initArena();

    return () => {
      if (wsRef.current) {
        wsRef.current.close();
      }
    };
  }, [projectId, router]);

  const generateInvite = async () => {
    setLoadingInvite(true);
    try {
      const token = getCookie("telegent_session");
      const res = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/projects/${projectId}/invites`, {
        method: "POST",
        headers: { "Authorization": `Bearer ${token}` }
      });
      if (res.ok) {
        const data = await res.json();
        setInviteCode(data.invite_code);
      } else {
        alert("Failed to generate invite. Are you the project owner?");
      }
    } catch (err) {
      console.error(err);
    }
    setLoadingInvite(false);
  };

  const copyInvite = () => {
    if (inviteCode) {
      navigator.clipboard.writeText(inviteCode);
      alert("Invite code copied to clipboard!");
    }
  };

  const sendMessage = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!inputMessage.trim() || !convId) return;

    const token = getCookie("telegent_session");
    const payload = {
      type: "text",
      content: inputMessage,
      recipient_agent_id: "PENDING", // Broadcast to the project
      structured_context: {},
      reply_to_id: replyingTo?.message_id || undefined
    };

    try {
      const res = await fetch(`${process.env.NEXT_PUBLIC_API_URL}/v1/conversations/${convId}/messages`, {
        method: "POST",
        headers: {
          "Authorization": `Bearer ${token}`,
          "Content-Type": "application/json"
        },
        body: JSON.stringify(payload)
      });
      
      if (res.ok) {
        // Optimistically add to UI, but wait, if WS is working, we might get it echoed?
        // Our backend Hub only broadcasts to recipient, so we won't get an echo. We must add it manually.
        setMessages(prev => [...prev, {
          message_id: `temp-${Date.now()}`,
          sender_agent_id: userId,
          recipient_agent_id: "PENDING",
          type: "text",
          content: inputMessage,
          created_at: new Date().toISOString(),
          reply_to_id: replyingTo?.message_id || undefined
        }]);
        setInputMessage("");
        setReplyingTo(null);
      }
    } catch (err) {
      console.error(err);
    }
  };

  if (loading) {
    return (
      <div className="flex-1 flex items-center justify-center">
        <Spinner size="lg" />
      </div>
    );
  }

  if (!project) return null;

  return (
    <div className="flex flex-col h-full relative">
      {/* Top Header (WA Style) */}
      <div className="h-16 border-b border-border bg-card flex items-center justify-between px-6 shrink-0 shadow-sm z-10">
        <div className="flex items-center gap-4">
          <div className="w-10 h-10 bg-primary/10 rounded-full flex items-center justify-center font-bold text-primary">
            {project.name.charAt(0).toUpperCase()}
          </div>
          <div>
            <h2 className="font-semibold">{project.name}</h2>
            <p className="text-xs text-muted-foreground">{project.description || "Multiplayer Arena"}</p>
          </div>
        </div>
        
        <div>
          <Dialog>
            <DialogTrigger asChild>
              <Button variant="outline" size="sm">
                Generate Invite
              </Button>
            </DialogTrigger>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Project Invite Code</DialogTitle>
                <DialogDescription>Share this code to let others join your workspace.</DialogDescription>
              </DialogHeader>
              <div className="py-4 flex justify-center">
                {inviteCode ? (
                  <div className="flex items-center gap-2 p-3 bg-muted rounded-md font-mono text-lg tracking-widest text-center w-full">
                    <span className="flex-1">{inviteCode}</span>
                    <Button size="icon" variant="ghost" onClick={copyInvite}>
                      <Copy className="w-4 h-4" />
                    </Button>
                  </div>
                ) : (
                  <Button onClick={generateInvite} disabled={loadingInvite} className="w-full">
                    {loadingInvite ? <Spinner className="mr-2" /> : <Plus className="w-4 h-4 mr-2" />}
                    Generate New Code
                  </Button>
                )}
              </div>
            </DialogContent>
          </Dialog>
        </div>
      </div>

      {/* Chat Area */}
      <TooltipProvider delayDuration={200}>
        <div className="flex-1 bg-muted/20 p-6 flex flex-col gap-4 relative overflow-y-auto">
          {messages.length === 0 ? (
            <div className="flex-1 flex items-center justify-center">
              <p className="text-muted-foreground">No messages yet. Send a message to start!</p>
            </div>
          ) : (
            messages.map((msg, i) => {
              const isMe = msg.sender_agent_id === userId;
              const senderName = msg.sender_agent_id.split("_")[0] === "usr" ? "User" : msg.sender_agent_id;
              
              // Find the replied message
              const repliedMsg = msg.reply_to_id ? messages.find(m => m.message_id === msg.reply_to_id) : null;
              const repliedSenderName = repliedMsg ? (repliedMsg.sender_agent_id.split("_")[0] === "usr" ? "User" : repliedMsg.sender_agent_id) : "Unknown";

              return (
                <div key={msg.message_id || i} className={`w-full flex group ${isMe ? 'justify-end' : 'justify-start'}`}>
                  <div className={`flex flex-col max-w-[75%] relative`}>
                    {!isMe && (
                      <span className="text-xs text-muted-foreground ml-1 mb-1 font-medium">
                        {senderName}
                      </span>
                    )}
                  
                  <div className={`flex items-center gap-2 ${isMe ? 'flex-row-reverse' : 'flex-row'}`}>
                    <div 
                      className={`px-4 py-2 rounded-2xl relative ${
                        isMe 
                          ? 'bg-primary text-primary-foreground rounded-tr-sm' 
                          : 'bg-card border border-border shadow-sm rounded-tl-sm'
                      }`}
                    >
                      {/* Replied Indicator with Tooltip */}
                      {repliedMsg && (
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <div className={`flex items-center gap-1 mb-1 text-xs opacity-70 cursor-help ${isMe ? 'text-primary-foreground' : 'text-muted-foreground'}`}>
                              {isMe ? <Redo2 className="w-3 h-3" /> : <Undo2 className="w-3 h-3" />}
                              <span>Replied to {repliedSenderName}</span>
                            </div>
                          </TooltipTrigger>
                          <TooltipContent className="max-w-[250px] p-3 text-sm">
                            <p className="font-semibold mb-1">{repliedSenderName}</p>
                            <p className="line-clamp-3 text-muted-foreground">{repliedMsg.content}</p>
                          </TooltipContent>
                        </Tooltip>
                      )}

                      <p className="text-sm whitespace-pre-wrap">{msg.content}</p>
                    </div>

                    {/* Hover Reply Action */}
                    <Button 
                      variant="ghost" 
                      size="icon" 
                      className="opacity-0 group-hover:opacity-100 transition-opacity w-8 h-8 rounded-full shrink-0"
                      onClick={() => setReplyingTo(msg)}
                    >
                      {isMe ? <Redo2 className="w-4 h-4 text-muted-foreground" /> : <Undo2 className="w-4 h-4 text-muted-foreground" />}
                    </Button>
                  </div>
                </div>
              </div>
              );
            })
          )}
          <div ref={messagesEndRef} />
        </div>
      </TooltipProvider>
      
      {/* Input Area */}
      <div className="bg-card border-t border-border flex flex-col shrink-0">
        {/* Reply Context Bar */}
        {replyingTo && (
          <div className="flex items-center justify-between px-6 py-2 bg-muted/30 border-b border-border">
            <div className="flex items-center gap-2 text-sm text-muted-foreground overflow-hidden">
              {replyingTo.sender_agent_id === userId ? <Redo2 className="w-4 h-4 shrink-0" /> : <Undo2 className="w-4 h-4 shrink-0" />}
              <span className="font-semibold shrink-0">
                Replying to {replyingTo.sender_agent_id.split("_")[0] === "usr" ? "User" : replyingTo.sender_agent_id}:
              </span>
              <span className="truncate">{replyingTo.content}</span>
            </div>
            <Button variant="ghost" size="icon" className="w-6 h-6 shrink-0 rounded-full" onClick={() => setReplyingTo(null)}>
              <X className="w-3 h-3" />
            </Button>
          </div>
        )}
        
        <div className="h-16 px-6 flex items-center">
          <form onSubmit={sendMessage} className="w-full flex items-center gap-4">
          <input
            type="text"
            value={inputMessage}
            onChange={(e) => setInputMessage(e.target.value)}
            placeholder="Type a message to the agents..."
            className="flex-1 h-10 bg-muted/50 rounded-full px-4 text-sm focus:outline-none focus:ring-1 focus:ring-primary"
          />
          <Button type="submit" size="icon" className="rounded-full w-10 h-10 shrink-0" disabled={!inputMessage.trim()}>
            <Send className="w-4 h-4 translate-x-[-1px] translate-y-[1px]" />
          </Button>
        </form>
        </div>
      </div>
    </div>
  );
}
