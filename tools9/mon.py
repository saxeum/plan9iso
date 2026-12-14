import socket, sys, time
s=socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); s.connect("/tmp/9front.mon"); s.settimeout(3)
s.sendall((" ".join(sys.argv[1:])+"\n").encode()); time.sleep(0.5)
try: print(s.recv(8192).decode('utf-8','replace'))
except Exception as e: print("err",e)
s.close()
